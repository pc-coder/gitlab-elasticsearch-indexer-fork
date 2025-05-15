package size

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/chunker"
)

const simpleChunkerTestContent = `This is a test content for chunking.
We will split this content into multiple chunks of a certain size.
We will use the simple size chunker.

This is not meant for testing with a parser,
since the parser is specifically for code content.

The simple chunker should split this content given a chunk size.
If the split does not occur at a new line, the simple chunker
will try to split at the last new line index.
`

const simpleChunkerTestChunk1 = `This is a test content for chunking.
We will split this content into multiple chunks of a certain size.
We will use the simple size chunker.

This is not meant for testing with a parser,
`

const simpleChunkerTestChunk2 = `since the parser is specifically for code content.

The simple chunker should split this content given a chunk size.
If the split does not occur at a new line, the simple chunker
`

const simpleChunkerTestChunk3 = `will try to split at the last new line index.
`

// Tests for New function

func TestNew(t *testing.T) {
	t.Parallel()

	options := chunker.ChunkOptions{
		ChunkSize:    200,
		ChunkOverlap: 0,
	}

	sizeChunker, err := New(options)
	require.NotNil(t, sizeChunker)
	require.NoError(t, err)
}

func TestNewWithTooLargeChunkOverlap(t *testing.T) {
	t.Parallel()

	options := chunker.ChunkOptions{
		ChunkSize:    10,
		ChunkOverlap: 10,
	}

	sizeChunker, err := New(options)
	require.Nil(t, sizeChunker)
	require.Error(t, err)
	require.Contains(t, err.Error(), "chunk overlap (10) must be less than chunk size (10)")
}

// Tests for ChunkFile function

func TestChunkFile(t *testing.T) {
	t.Parallel()

	options := chunker.ChunkOptions{
		ChunkSize: 200,
	}

	file := chunker.File{
		FilePath: "test-file.txt",
		Content:  simpleChunkerTestContent,
	}

	sizeChunker, _ := New(options)
	chunks := sizeChunker.ChunkFile(file)
	require.Len(t, chunks, 3)

	// Test values that are the same in all chunks
	for _, chunk := range chunks {
		require.Equal(t, file.FilePath, chunk.FilePath)
		require.Equal(t, chunker.FileContentType, chunk.ContentType)
		require.Equal(t, file.FilePath, chunk.ContentName)
		require.Equal(t, "", chunk.Language)
	}

	// Test values related to the chunk

	chunk1 := chunks[0]
	expectedChunk1StartByte := 0
	expectedChunk1Length := len(simpleChunkerTestChunk1)
	require.Equal(t, simpleChunkerTestChunk1, chunk1.Content)
	require.Equal(t, expectedChunk1StartByte, chunk1.StartByte)
	require.Equal(t, expectedChunk1Length, chunk1.Length)

	chunk2 := chunks[1]
	expectedChunk2StartByte := len(simpleChunkerTestChunk1)
	expectedChunk2Length := len(simpleChunkerTestChunk2)
	require.Equal(t, simpleChunkerTestChunk2, chunk2.Content)
	require.Equal(t, expectedChunk2StartByte, chunk2.StartByte)
	require.Equal(t, expectedChunk2Length, chunk2.Length)

	chunk3 := chunks[2]
	expectedChunk3StartByte := len(simpleChunkerTestChunk1) + len(simpleChunkerTestChunk2)
	expectedChunk3Length := len(simpleChunkerTestChunk3)
	require.Equal(t, simpleChunkerTestChunk3, chunk3.Content)
	require.Equal(t, expectedChunk3StartByte, chunk3.StartByte)
	require.Equal(t, expectedChunk3Length, chunk3.Length)
}

func TestChunkFileWithOverlap(t *testing.T) {
	t.Parallel()

	options := chunker.ChunkOptions{
		ChunkSize:    5,
		ChunkOverlap: 1,
	}

	file := chunker.File{
		FilePath: "test-file.txt",
		Content:  "1234567890",
	}

	sizeChunker, _ := New(options)
	chunks := sizeChunker.ChunkFile(file)
	require.Len(t, chunks, 3)

	chunk1 := chunks[0]
	require.Equal(t, "12345", chunk1.Content)
	require.Equal(t, 0, chunk1.StartByte)

	chunk2 := chunks[1]
	require.Equal(t, "56789", chunk2.Content)
	require.Equal(t, 4, chunk2.StartByte)

	chunk3 := chunks[2]
	require.Equal(t, "90", chunk3.Content)
	require.Equal(t, 8, chunk3.StartByte)
}

func TestEmptyFile(t *testing.T) {
	t.Parallel()

	options := chunker.ChunkOptions{
		ChunkSize: 200,
	}

	file := chunker.File{
		FilePath: "empty-file.txt",
		Content:  "",
	}

	sizeChunker, _ := New(options)
	chunks := sizeChunker.ChunkFile(file)
	require.Empty(t, chunks)
}

// Tests for ChunkFiles function

func TestChunkFiles(t *testing.T) {
	t.Parallel()

	options := chunker.ChunkOptions{
		ChunkSize: 200,
	}

	files := []chunker.File{
		{
			FilePath: "file1.txt",
			Content:  "This is a short file",
		},
		{
			FilePath: "file2.txt",
			Content:  simpleChunkerTestContent,
		},
	}

	sizeChunker, _ := New(options)
	chunks := sizeChunker.ChunkFiles(files)

	// First file should generate 1 chunk, second file should generate 3 chunks
	require.Len(t, chunks, 4)

	// Check first file's chunk
	require.Equal(t, "file1.txt", chunks[0].FilePath)
	require.Equal(t, "This is a short file", chunks[0].Content)

	// Check that the second file's chunks are correct
	require.Equal(t, "file2.txt", chunks[1].FilePath)
	require.Equal(t, "file2.txt", chunks[2].FilePath)
	require.Equal(t, "file2.txt", chunks[3].FilePath)
}

func TestEmptyFiles(t *testing.T) {
	t.Parallel()

	options := chunker.ChunkOptions{
		ChunkSize: 200,
	}

	sizeChunker, _ := New(options)
	chunks := sizeChunker.ChunkFiles([]chunker.File{})
	require.Empty(t, chunks)
}
