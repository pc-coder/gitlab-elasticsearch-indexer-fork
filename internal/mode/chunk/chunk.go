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
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/indexer"
	elasticsearchIndexer "gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/indexer/elasticsearch"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/streamer"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/shared"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/shared/binary"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/shared/gitaly"
)

var validAdapters = [...]types.AdapterType{
	types.PostgreSQLAdapter,
	types.OpenSearchAdapter,
	types.ElasticsearchAdapter,
}

type Options struct {
	ProjectID       uint64               `json:"project_id"`
	FromSHA         string               `json:"from_sha"`
	ToSHA           string               `json:"to_sha"`
	CorrelationID   string               `json:"correlation_id"`
	SchemaVersion   uint16               `json:"schema_version"`
	ForceReindex    bool                 `json:"force_reindex"`
	ChunkSize       uint16               `json:"chunk_size"`
	ChunkOverlap    uint16               `json:"chunk_overlap"`
	GitalyConfig    gitaly.StorageConfig `json:"gitaly_config"`
	Timeout         string               `json:"timeout"`
	GitalyBatchSize uint16               `json:"gitaly_batch_size"`
	PartitionName   string               `json:"partition_name"`
	PartitionNumber uint16               `json:"partition_number"`
	ElasticBulkSize uint16               `json:"elastic_bulk_size"`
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

// Create the chunker with the provided options
func createChunker(options Options) (chunker.Chunker, error) {
	chunkOpts := chunker.ChunkOptions{
		ChunkSize:    options.ChunkSize,
		ChunkOverlap: options.ChunkOverlap,
	}

	// Create a size chunker directly
	sizeChunker, err := size.New(chunkOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to create SizeChunker: %w", err)
	}

	return sizeChunker, nil
}

// Create the vector store indexer based on the specified connection type
func createVectorStoreIndexer(ctx context.Context, conn types.Connection, options Options) (indexer.IndexingStrategy, error) {
	var indexingStrategy indexer.IndexingStrategy
	var err error

	switch conn.GetAdapterType() {
	case types.ElasticsearchAdapter:
		esConn := conn.(types.ElasticsearchConnection)
		esClient := elasticsearch.New(esConn)

		if err := esClient.Connect(ctx); err != nil {
			return nil, fmt.Errorf("failed to connect to elasticsearch: %w", err)
		}

		indexName := fmt.Sprintf("%s_%d", options.PartitionName, options.PartitionNumber)

		indexingStrategy, err = elasticsearchIndexer.New(esClient, indexName, int(options.ElasticBulkSize))
		if err != nil {
			return nil, fmt.Errorf("failed to create elasticsearch indexer: %w", err)
		}

	case types.PostgreSQLAdapter:
		// TODO: Implement PostgreSQL indexing strategy https://gitlab.com/gitlab-org/gitlab/-/issues/545483
		return nil, fmt.Errorf("indexing not implemented for adapter: %s", conn.GetAdapterType())

	case types.OpenSearchAdapter:
		// TODO: Implement OpenSearch indexing strategy https://gitlab.com/gitlab-org/gitlab/-/issues/545483
		return nil, fmt.Errorf("indexing not implemented for adapter: %s", conn.GetAdapterType())

	default:
		return nil, fmt.Errorf("unknown adapter: %s", conn.GetAdapterType())
	}

	return indexingStrategy, nil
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

	// Parse connection parameters
	conn, err := parseConnection(cmdOpts.AdapterType, cmdOpts.ConnectionJSON)
	if err != nil {
		return err
	}

	// Create the stdout streamer
	stdoutStreamer := streamer.NewStdout()

	// Stream version info
	if err = stdoutStreamer.StreamSingle(&streamer.IndexerVersionInfo{
		Version:   buildOpts.Version,
		BuildTime: buildOpts.BuildTime,
	}); err != nil {
		slog.Error("failed to stream indexer version info", "error", err)
		return nil
	}

	// Create code chunker
	chunker, err := createChunker(options)
	if err != nil {
		return err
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

	// Create the vector store indexer based on adapter type
	vectorStoreIndexer, err := createVectorStoreIndexer(ctx, conn, options)
	if err != nil {
		return err
	}

	// Create the chunk mode indexer
	chunkModeIndexer := NewChunkIndexer(options, stdoutStreamer, chunker, byteConverter, gitalyClient, vectorStoreIndexer)

	// Start indexing
	if err = chunkModeIndexer.PerformIndexing(ctx); err != nil {
		return err
	}

	// Once indexing is done, make sure to close I/O components

	if err = gitalyClient.Close(); err != nil {
		slog.Error("failed to close gitaly client", "error", err)
	}

	if err = vectorStoreIndexer.Close(ctx); err != nil {
		slog.Error("failed to close vector store indexer", "error", err)
	}

	if err = stdoutStreamer.Close(); err != nil {
		slog.Error("failed to close streamer", "error", err)
	}

	// Return no error
	return nil
}

// Chunk represents the chunk mode indexer
type ChunkIndexer struct {
	options            Options
	chunker            chunker.Chunker
	stdoutStreamer     *streamer.Streamer
	byteConverter      *types.ByteConverter
	gitalyClient       *gitaly.GitalyClient
	vectorStoreIndexer indexer.IndexingStrategy
}

func NewChunkIndexer(options Options, s *streamer.Streamer, chunker chunker.Chunker, byteConverter *types.ByteConverter, gitalyClient *gitaly.GitalyClient, vectorStoreIndexer indexer.IndexingStrategy) *ChunkIndexer {
	return &ChunkIndexer{
		options:            options,
		stdoutStreamer:     s,
		chunker:            chunker,
		byteConverter:      byteConverter,
		gitalyClient:       gitalyClient,
		vectorStoreIndexer: vectorStoreIndexer,
	}
}

func (chunk *ChunkIndexer) PerformIndexing(ctx context.Context) error {
	err := chunk.gitalyClient.EachFileChangeBatched(ctx, chunk.BulkIndex, chunk.BulkDelete, int(chunk.options.GitalyBatchSize))
	if err != nil {
		return fmt.Errorf("chunk.gitalyClient.EachFileChangeBatched: %w", err)
	}

	return nil
}

func (chunk *ChunkIndexer) BulkDelete(ctx context.Context, paths []string) error {
	err := chunk.vectorStoreIndexer.DeletePaths(ctx, chunk.options.ProjectID, paths)
	if err != nil {
		return fmt.Errorf("chunk.vectorStoreIndexer.DeletePaths: %w", err)
	}

	return nil
}

func (chunk *ChunkIndexer) BulkIndex(ctx context.Context, gitFiles []gitaly.File) error {
	slog.Debug("Updated files", "count", len(gitFiles))

	// build files for chunking, filtering out binary files as we only want to chunk text content
	files := make([]types.File, 0)
	for _, file := range gitFiles {
		if binary.DetectBinary(file.Content) {
			slog.Debug("Skipping binary file", "path", file.Path)
			continue
		}

		files = append(files, types.File{
			Path:    file.Path,
			Content: chunk.byteConverter.TryConvertBytesToString(file.Content),
			OID:     file.Oid,
		})
	}

	// chunk files
	chunks, err := chunk.chunker.ChunkFiles(ctx, files)
	if err != nil {
		return fmt.Errorf("failed to chunk files: %w", err)
	}
	slog.Debug("chunked files", "count", len(chunks))

	// Index chunks and get the IDs
	chunkIDs, err := chunk.vectorStoreIndexer.Index(ctx, chunk.options.ProjectID, chunks)
	if err != nil {
		return fmt.Errorf("failed to index chunks: %w", err)
	}

	// Stream indexed chunk IDs for this batch
	if len(chunkIDs) > 0 {
		records := make([]streamer.Record, 0, len(chunkIDs))
		for _, id := range chunkIDs {
			records = append(records, &streamer.IndexedChunkInfo{
				ID: id,
			})
		}

		if err := chunk.stdoutStreamer.Stream(records); err != nil {
			slog.Error("failed to stream indexed chunk info", "error", err)
		}
	}

	return nil
}
