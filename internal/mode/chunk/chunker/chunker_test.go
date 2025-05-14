package chunker_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/chunker"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/chunker/size"
)

func TestChunkerInterface(t *testing.T) {
	t.Parallel()

	options := chunker.ChunkOptions{
		ChunkSize: 200,
	}

	// Test that the size chunker correctly implements the Chunker interface
	var sizeChunker chunker.Chunker = size.New(options)
	require.NotNil(t, sizeChunker)

	// Test chunking a simple file
	files := []chunker.File{
		{
			FilePath: "test.txt",
			Content:  "Test content",
		},
	}

	chunks := sizeChunker.ChunkFiles(files)
	require.Len(t, chunks, 1)
	require.Equal(t, "test.txt", chunks[0].FilePath)
	require.Equal(t, "Test content", chunks[0].Content)

	// Test with empty files
	emptyChunks := sizeChunker.ChunkFiles([]chunker.File{})
	require.Empty(t, emptyChunks)
}
