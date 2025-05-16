package chunker

import (
	"context"
)

// Chunker represents a type that can chunk files into smaller pieces
type Chunker interface {
	// ChunkFiles processes a slice of files and returns chunks
	ChunkFiles(ctx context.Context, files []File) ([]Chunk, error)
}
