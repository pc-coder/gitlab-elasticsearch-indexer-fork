package size

import (
	"strings"

	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/chunker"
)

// Chunker implements the chunker.Chunker interface using size-based chunking
type Chunker struct {
	options chunker.ChunkOptions
}

// New creates a new size-based chunker with the provided options
func New(options chunker.ChunkOptions) chunker.Chunker {
	return &Chunker{
		options: options,
	}
}

// ChunkFiles implements the chunker.Chunker interface
func (c *Chunker) ChunkFiles(files []chunker.File) []chunker.Chunk {
	if len(files) == 0 {
		return []chunker.Chunk{}
	}

	var chunks []chunker.Chunk
	for _, file := range files {
		fileChunks := c.ChunkFile(file)
		chunks = append(chunks, fileChunks...)
	}

	return chunks
}

// ChunkFile implements the chunker.Chunker interface
func (c *Chunker) ChunkFile(file chunker.File) []chunker.Chunk {
	baseChunkInfo := chunker.Chunk{
		FilePath:    file.FilePath,
		ContentType: chunker.FileContentType,
		ContentName: file.FilePath,
		Language:    "",
	}
	return c.chunkContent(file.Content, baseChunkInfo)
}

func (c *Chunker) chunkContent(content string, baseChunkInfo chunker.Chunk) []chunker.Chunk {
	var chunks []chunker.Chunk

	chunkSize := int(c.options.ChunkSize)
	if chunkSize <= 0 {
		// Default to 1000 if not specified
		chunkSize = 1000
	}

	remainingContent := content
	startByte := 0
	for {
		contentLength := len(remainingContent)
		if contentLength == 0 {
			break
		}

		if contentLength <= chunkSize {
			chunks = append(chunks, c.buildChunk(baseChunkInfo, remainingContent, startByte))

			// we've reached the end of the content
			break
		}

		endIndex := chunkSize
		chunkText := remainingContent[0:endIndex]
		lastNewlineIndex := strings.LastIndex(chunkText, "\n")

		// if there is a new line, use the last new line as the actual end index
		// This way we ensure chunks break at natural line boundaries
		if lastNewlineIndex != -1 {
			endIndex = lastNewlineIndex + 1 // +1 to include the newline character in the current chunk
			chunkText = remainingContent[0:endIndex]
		}

		chunks = append(chunks, c.buildChunk(baseChunkInfo, chunkText, startByte))

		// move the startByte, and set the remainingContent
		startByte = startByte + endIndex
		remainingContent = remainingContent[endIndex:]
	}

	return chunks
}

func (c *Chunker) buildChunk(baseChunkInfo chunker.Chunk, chunkText string, startByte int) chunker.Chunk {
	return chunker.Chunk{
		FilePath:    baseChunkInfo.FilePath,
		ContentType: baseChunkInfo.ContentType,
		ContentName: baseChunkInfo.ContentName,
		Language:    baseChunkInfo.Language,
		Content:     chunkText,
		StartByte:   startByte,
		Length:      len(chunkText),
	}
}
