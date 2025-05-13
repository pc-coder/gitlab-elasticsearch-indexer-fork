package chunker

import (
	"testing"

	"github.com/stretchr/testify/require"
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

func TestChunkBySize(t *testing.T) {
	t.Parallel()

	options := ChunkOptions{
		ChunkSize: 200,
	}

	chunks := ChunkBySize(simpleChunkerTestContent, options)
	require.Len(t, chunks, 3)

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
