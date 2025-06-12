package chunker

import (
	"context"

	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
)

// Chunker represents a type that can chunk files into smaller pieces
type Chunker interface {
	// ChunkFiles processes a slice of files and returns chunks
	ChunkFiles(ctx context.Context, files []types.File) ([]Chunk, error)
}
