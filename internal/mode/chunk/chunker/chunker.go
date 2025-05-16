package chunker

// Chunker represents a type that can chunk files into smaller pieces
type Chunker interface {
	// ChunkFiles processes a slice of files and returns chunks
	ChunkFiles(files []File) []Chunk
}
