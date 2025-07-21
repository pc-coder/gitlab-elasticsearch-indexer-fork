package chunk

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/chunker"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/streamer"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/shared/gitaly"
)

func TestCreateChunker(t *testing.T) {
	t.Parallel()

	// Valid options
	chunker, err := createChunker(Options{ChunkSize: 1000, ChunkOverlap: 100})
	require.NoError(t, err)
	require.NotNil(t, chunker)

	// Zero chunk size uses default
	chunker, err = createChunker(Options{ChunkSize: 0, ChunkOverlap: 100})
	require.NoError(t, err)
	require.NotNil(t, chunker)

	// Overlap >= size should fail
	_, err = createChunker(Options{ChunkSize: 100, ChunkOverlap: 100})
	require.Error(t, err)

	_, err = createChunker(Options{ChunkSize: 100, ChunkOverlap: 200})
	require.Error(t, err)
}

func TestCreateVectorStoreIndexer(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	options := Options{PartitionName: "test", PartitionNumber: 1, ElasticBulkSize: 100}

	// Elasticsearch - may succeed or fail depending on environment
	esConn := types.ElasticsearchConnection{URL: []string{"http://localhost:9200"}}
	indexer, err := createVectorStoreIndexer(ctx, esConn, options)
	if err == nil {
		require.NotNil(t, indexer)
	}

	// Unimplemented adapters should fail
	pgConn := types.PostgreSQLConnection{Host: "localhost", Port: 5432}
	_, err = createVectorStoreIndexer(ctx, pgConn, Options{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "indexing not implemented for adapter: postgresql")

	osConn := types.OpenSearchConnection{URL: []string{"http://localhost:9200"}}
	_, err = createVectorStoreIndexer(ctx, osConn, Options{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "indexing not implemented for adapter: opensearch")

	// Unknown adapter should fail
	_, err = createVectorStoreIndexer(ctx, mockUnknownConnection{}, Options{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unknown adapter: unknown")
}

func TestOptionsDecoding(t *testing.T) {
	t.Parallel()

	// Valid JSON
	validJSON := `{"project_id": 123, "from_sha": "abc", "to_sha": "def", "chunk_size": 1000, "gitaly_config": {}}`
	var options Options
	decoder := json.NewDecoder(strings.NewReader(validJSON))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&options)
	require.NoError(t, err)
	require.Equal(t, uint64(123), options.ProjectID)
	require.Equal(t, uint16(1000), options.ChunkSize)

	// Invalid JSON should fail
	invalidJSON := `{"project_id": 123, "invalid_json"`
	decoder = json.NewDecoder(strings.NewReader(invalidJSON))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&options)
	require.Error(t, err)

	// Unknown fields should fail
	unknownFieldJSON := `{"project_id": 123, "unknown_field": "value"}`
	decoder = json.NewDecoder(strings.NewReader(unknownFieldJSON))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&options)
	require.Error(t, err)

	// Wrong type should fail
	wrongTypeJSON := `{"project_id": "not-a-number"}`
	decoder = json.NewDecoder(strings.NewReader(wrongTypeJSON))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&options)
	require.Error(t, err)
}

func TestChunkIndexerBulkDelete(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Successful deletion
	mockIndexer := &mockIndexingStrategy{}
	chunkIndexer := &ChunkIndexer{
		options:            Options{ProjectID: 123},
		vectorStoreIndexer: mockIndexer,
	}

	paths := []string{"file1.go", "file2.go"}
	err := chunkIndexer.BulkDelete(ctx, paths)
	require.NoError(t, err)
	require.Equal(t, paths, mockIndexer.deletedPaths)

	// Indexer error
	mockIndexer = &mockIndexingStrategy{deleteError: fmt.Errorf("deletion failed")}
	chunkIndexer.vectorStoreIndexer = mockIndexer
	err = chunkIndexer.BulkDelete(ctx, []string{"file.go"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "chunk.vectorStoreIndexer.DeletePaths")
}

func TestChunkIndexerBulkIndex(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	byteConverter, _ := types.NewByteConverter(1024 * 1024)

	// Successful indexing
	mockChunker := &mockChunker{}
	mockIndexer := &mockIndexingStrategy{chunkIDs: []string{"chunk1"}}
	mockStreamer := streamer.NewStdout()

	chunkIndexer := &ChunkIndexer{
		options:            Options{ProjectID: 123},
		chunker:            mockChunker,
		vectorStoreIndexer: mockIndexer,
		stdoutStreamer:     mockStreamer,
		byteConverter:      byteConverter,
	}

	gitFiles := []gitaly.File{{Path: "file1.go", Content: []byte("package main"), Oid: "abc123"}}
	err := chunkIndexer.BulkIndex(ctx, gitFiles)
	require.NoError(t, err)

	// Binary file should be skipped
	binaryFile := []gitaly.File{{Path: "image.png", Content: []byte{0x89, 0x50, 0x4E, 0x47}, Oid: "def456"}}
	err = chunkIndexer.BulkIndex(ctx, binaryFile)
	require.NoError(t, err)

	// Chunker error
	mockChunker.err = fmt.Errorf("chunking failed")
	err = chunkIndexer.BulkIndex(ctx, gitFiles)
	require.Error(t, err)

	// Indexer error
	mockChunker.err = nil
	mockIndexer.indexError = fmt.Errorf("indexing failed")
	err = chunkIndexer.BulkIndex(ctx, gitFiles)
	require.Error(t, err)
}

// Mock implementations
type mockUnknownConnection struct{}

func (m mockUnknownConnection) GetAdapterType() types.AdapterType {
	return "unknown"
}

type mockIndexingStrategy struct {
	deleteError  error
	indexError   error
	deletedPaths []string
	chunkIDs     []string
}

func (m *mockIndexingStrategy) DeletePaths(ctx context.Context, projectID uint64, paths []string) error {
	m.deletedPaths = paths
	return m.deleteError
}

func (m *mockIndexingStrategy) Index(ctx context.Context, projectID uint64, chunks []chunker.Chunk) ([]string, error) {
	if m.indexError != nil {
		return nil, m.indexError
	}
	return m.chunkIDs, nil
}

func (m *mockIndexingStrategy) Flush(ctx context.Context) ([]string, error) {
	return nil, nil
}

func (m *mockIndexingStrategy) Close(ctx context.Context) error {
	return nil
}

type mockChunker struct {
	err error
}

func (m *mockChunker) ChunkFiles(ctx context.Context, files []types.File) ([]chunker.Chunk, error) {
	if m.err != nil {
		return nil, m.err
	}

	chunks := make([]chunker.Chunk, 0)
	for _, file := range files {
		chunks = append(chunks, chunker.Chunk{
			Path:    file.Path,
			Content: file.Content,
			OID:     file.OID,
		})
	}
	return chunks, nil
}
