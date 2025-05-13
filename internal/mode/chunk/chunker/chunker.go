package chunker

import (
	"strings"
)

func GenerateChunks(files []File, options ChunkOptions) []Chunk {
	if len(files) == 0 {
		return []Chunk{}
	}

	return SimpleChunking(files, options)
}

func SimpleChunking(files []File, options ChunkOptions) []Chunk {
	var chunks []Chunk

	for _, file := range files {
		contentChunks := ChunkBySize(file.Content, options)
		for _, contentChunk := range contentChunks {
			contentChunk.FilePath = file.FilePath
			contentChunk.ContentType = "file"
			contentChunk.ContentName = file.FilePath
			contentChunk.Language = ""
			chunks = append(chunks, contentChunk)
		}
	}

	return chunks
}

func ChunkBySize(content string, options ChunkOptions) []Chunk {
	var chunks []Chunk

	chunkSize := int(options.ChunkSize)

	remainingContent := content
	startByte := 0
	for {
		contentLength := len(remainingContent)
		if contentLength == 0 {
			break
		}

		if contentLength <= chunkSize {
			chunk := Chunk{
				Content:   remainingContent,
				StartByte: startByte,
				Length:    len(remainingContent),
			}
			chunks = append(chunks, chunk)

			// we've reached the end of the content
			break
		}

		endIndex := chunkSize
		chunkContent := remainingContent[0:endIndex]
		lastNewlineIndex := strings.LastIndex(chunkContent, "\n")

		// if there is a new line, use the last new line as the actual end index
		// and get the content only up to after the new line
		if lastNewlineIndex != -1 {
			endIndex = lastNewlineIndex + 1
			chunkContent = remainingContent[0:endIndex]
		}

		chunk := Chunk{
			Content:   chunkContent,
			StartByte: startByte,
			Length:    len(chunkContent),
		}
		chunks = append(chunks, chunk)

		// move the startByte, and set the remainingContent
		startByte = startByte + endIndex
		remainingContent = remainingContent[endIndex:]
	}

	return chunks
}
