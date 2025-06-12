package chunk

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/chunker"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/chunker/size"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/client/elasticsearch"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/client/opensearch"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/client/postgresql"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/streamer"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/shared"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/shared/gitaly"
)

var validAdapters = [...]types.AdapterType{
	types.PostgreSQLAdapter,
	types.OpenSearchAdapter,
	types.ElasticsearchAdapter,
}

type Options struct {
	ProjectID     uint64               `json:"project_id"`
	FromSHA       string               `json:"from_sha"`
	ToSHA         string               `json:"to_sha"`
	CorrelationID string               `json:"correlation_id"`
	SchemaVersion uint16               `json:"schema_version"`
	ForceReindex  bool                 `json:"force_reindex"`
	ChunkSize     uint16               `json:"chunk_size"`
	ChunkOverlap  uint16               `json:"chunk_overlap"`
	GitalyConfig  gitaly.StorageConfig `json:"gitaly_config"`
	Timeout       string               `json:"timeout"`
	BatchSize     uint16               `json:"batch_size"`
}

func decodeConnection[T any](connectionJSON string, adapterType types.AdapterType) (T, error) {
	var result T
	decoder := json.NewDecoder(strings.NewReader(connectionJSON))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&result); err != nil {
		return result, fmt.Errorf("failed to parse %s connection: %w", adapterType, err)
	}

	return result, nil
}

// parseConnection parses the connection JSON string based on the adapter type
func parseConnection(adapterType types.AdapterType, connectionJSON string) (types.Connection, error) {
	switch adapterType {
	case types.PostgreSQLAdapter:
		result, err := decodeConnection[types.PostgreSQLConnection](connectionJSON, adapterType)
		if err != nil {
			return nil, err
		}
		return result, nil

	case types.OpenSearchAdapter:
		result, err := decodeConnection[types.OpenSearchConnection](connectionJSON, adapterType)
		if err != nil {
			return nil, err
		}
		return result, nil

	case types.ElasticsearchAdapter:
		result, err := decodeConnection[types.ElasticsearchConnection](connectionJSON, adapterType)
		if err != nil {
			return nil, err
		}
		return result, nil

	default:
		return nil, fmt.Errorf("unknown adapter: %s", adapterType)
	}
}

func isValidAdapter(adapter types.AdapterType) bool {
	for _, validAdapter := range validAdapters {
		if adapter == validAdapter {
			return true
		}
	}
	return false
}

// CommandOptions contains all the parsed command-line flags
type CommandOptions struct {
	AdapterType    types.AdapterType
	OptionsJSON    string
	ConnectionJSON string
}

// parseFlags parses command line flags and validates them
func parseFlags() (CommandOptions, error) {
	var opts CommandOptions
	var adapterStr string

	flag.StringVar(&opts.OptionsJSON, "options", "", "JSON string of options for chunking")

	validAdaptersList := make([]string, len(validAdapters))
	for i, adapter := range validAdapters {
		validAdaptersList[i] = string(adapter)
	}
	flag.StringVar(&adapterStr, "adapter", "", fmt.Sprintf("Adapter to use (%s)", strings.Join(validAdaptersList, ", ")))
	flag.StringVar(&opts.ConnectionJSON, "connection", "", "JSON string of connection parameters")
	flag.Parse()

	if adapterStr == "" {
		return CommandOptions{}, fmt.Errorf("-adapter flag is required")
	}

	if opts.OptionsJSON == "" {
		return CommandOptions{}, fmt.Errorf("-options flag is required")
	}

	if opts.ConnectionJSON == "" {
		return CommandOptions{}, fmt.Errorf("-connection flag is required")
	}

	opts.AdapterType = types.AdapterType(adapterStr)
	if !isValidAdapter(opts.AdapterType) {
		return CommandOptions{}, fmt.Errorf("invalid adapter: %s, must be one of: %s", opts.AdapterType, strings.Join(validAdaptersList, ", "))
	}

	return opts, nil
}

// Run executes the chunk mode with the provided arguments and options
func Run(buildOpts shared.BuildOpts) error {
	cmdOpts, err := parseFlags()
	if err != nil {
		return err
	}

	slog.Debug("parsing options", "optionsJSON", cmdOpts.OptionsJSON)
	options := Options{}
	decoder := json.NewDecoder(strings.NewReader(cmdOpts.OptionsJSON))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&options); err != nil {
		return fmt.Errorf("failed to parse options: %w", err)
	}

	timeout, err := time.ParseDuration(options.Timeout)
	if err != nil {
		return fmt.Errorf("failed to parse Timeout: %v with error %w", options.Timeout, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	slog.Debug("created ctx", "ctx", ctx)
	// TODO: Use context for all indexing/parsing operations.

	// Parse connection parameters
	conn, err := parseConnection(cmdOpts.AdapterType, cmdOpts.ConnectionJSON)
	if err != nil {
		return err
	}

	s := streamer.NewStdout()

	// Stream version info
	streamErr := s.StreamSingle(&streamer.IndexerVersionInfo{
		Version:   buildOpts.Version,
		BuildTime: buildOpts.BuildTime,
	})
	if streamErr != nil {
		slog.Error("failed to stream indexer version info", "error", streamErr)
		return nil
	}

	// Create a chunker with the provided options
	chunkOpts := chunker.ChunkOptions{
		ChunkSize:    options.ChunkSize,
		ChunkOverlap: options.ChunkOverlap,
	}

	// Create a size chunker directly
	sizeChunker, err := size.New(chunkOpts)
	if err != nil {
		return fmt.Errorf("failed to create SizeChunker: with error %w", err)
	}

	// Initiate classes for reading git files
	limitFileSize := int64(1024 * 1024)
	byteConverter, err := types.NewByteConverter(limitFileSize)
	if err != nil {
		return fmt.Errorf("NewByteConverter %w", err)
	}
	gitalyClient, err := gitaly.NewGitalyClient(ctx, &options.GitalyConfig, options.ProjectID, options.FromSHA, options.ToSHA, limitFileSize)
	if err != nil {
		return fmt.Errorf("NewGitalyClient %w", err)
	}

	bulkDelFunc := func(paths []string) error {
		slog.Debug("Paths for deletion", "count", len(paths))

		return nil
	}

	bulkPutFunc := func(gitFiles []gitaly.File) error {
		slog.Debug("Updated files", "count", len(gitFiles))

		// build files for chunking
		files := []types.File{}
		for _, file := range gitFiles {
			files = append(files, types.File{
				Path:    file.Path,
				Content: byteConverter.TryConvertBytesToString(file.Content),
				OID:     file.Oid,
			})
		}

		// chunk files
		chunks, err := sizeChunker.ChunkFiles(ctx, files)
		if err != nil {
			return fmt.Errorf("failed to chunk files: with error %w", err)
		}
		slog.Debug("chunked files", "count", len(chunks))

		return nil
	}

	err = gitalyClient.EachFileChangeBatched(ctx, bulkPutFunc, bulkDelFunc, int(options.BatchSize))
	if err != nil {
		return fmt.Errorf("EachFileChangeBatched %w", err)
	}

	gitalyClient.Close()

	// For demonstration purposes, log the connection info
	switch conn.GetAdapterType() {
	case types.PostgreSQLAdapter:
		pgConn := conn.(types.PostgreSQLConnection)
		slog.Debug("parsed postgresql connection", "connection", pgConn)

		pgClient := postgresql.New(pgConn)
		slog.Debug("new postgresql client", "client", pgClient)

		// Connect to the backend
		if err := pgClient.Connect(ctx); err != nil {
			return fmt.Errorf("failed to connect to postgresql: %w", err)
		}
	case types.OpenSearchAdapter:
		osConn := conn.(types.OpenSearchConnection)
		slog.Debug("parsed opensearch connection", "connection", osConn)

		osClient := opensearch.New(osConn)
		slog.Debug("new opensearch client", "client", osClient)

		// Connect to the backend
		if err := osClient.Connect(ctx); err != nil {
			return fmt.Errorf("failed to connect to opensearch: %w", err)
		}
	case types.ElasticsearchAdapter:
		esConn := conn.(types.ElasticsearchConnection)
		slog.Debug("parsed elasticsearch connection", "connection", esConn)

		esClient := elasticsearch.New(esConn)
		slog.Debug("new elasticsearch client", "client", esClient)

		// Connect to the backend
		if err := esClient.Connect(ctx); err != nil {
			return fmt.Errorf("failed to connect to elasticsearch: %w", err)
		}
	}

	// For demonstration, stream some sample chunk info
	streamErr = s.Stream([]streamer.Record{
		&streamer.IndexedChunkInfo{
			ID: "123",
		},
		&streamer.IndexedChunkInfo{
			ID: "567",
		},
	})
	if streamErr != nil {
		slog.Error("failed to stream indexed chunk info", "error", streamErr)
	}

	if err := s.Close(); err != nil {
		slog.Error("failed to close streamer", "error", err)
	}

	return nil
}
