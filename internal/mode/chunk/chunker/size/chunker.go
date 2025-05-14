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
		fileChunks := c.ChunkContent(file.Content, file.FilePath)
		chunks = append(chunks, fileChunks...)
	}

	return chunks
}

// ChunkContent implements the chunker.Chunker interface
func (c *Chunker) ChunkContent(content string, filePath string) []chunker.Chunk {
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
			chunk := chunker.Chunk{
				FilePath:    filePath,
				ContentType: "file",
				ContentName: filePath,
				Language:    "",
				Content:     remainingContent,
				StartByte:   startByte,
				Length:      len(remainingContent),
			}
			chunks = append(chunks, chunk)

			// we've reached the end of the content
			break
		}

		endIndex := chunkSize
		chunkContent := remainingContent[0:endIndex]
		lastNewlineIndex := strings.LastIndex(chunkContent, "\n")

		// if there is a new line, use the last new line as the actual end index
		// This way we ensure chunks break at natural line boundaries
		if lastNewlineIndex != -1 {
			endIndex = lastNewlineIndex + 1 // +1 to include the newline character in the current chunk
			chunkContent = remainingContent[0:endIndex]
		}

		chunk := chunker.Chunk{
			FilePath:    filePath,
			ContentType: "file",
			ContentName: filePath,
			Language:    "",
			Content:     chunkContent,
			StartByte:   startByte,
			Length:      len(chunkContent),
		}
		chunks = append(chunks, chunk)

		// move the startByte, and set the remainingContent
		startByte = startByte + endIndex
		remainingContent = remainingContent[endIndex:]
	}

	return chunks
}
