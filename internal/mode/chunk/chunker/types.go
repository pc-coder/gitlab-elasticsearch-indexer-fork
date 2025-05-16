package chunker

// ContentType represents the type of content in a chunk
type ContentType string

const (
	FileContentType ContentType = "file"
)

// Set the default chunk size to 1000
const DefaultChunkSize = 1000

// ChunkOptions contains configuration for the chunking process
type ChunkOptions struct {
	ChunkSize    uint16 `json:"chunk_size"`
	ChunkOverlap uint16 `json:"chunk_overlap"`
}

// File represents a file to be chunked
type File struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Chunk represents a chunk of content from a file
type Chunk struct {
	Path      string      `json:"path"`
	Type      ContentType `json:"type"`
	Name      string      `json:"name"`
	Language  string      `json:"language"`
	Content   string      `json:"content"`
	StartByte int         `json:"start_byte"`
	Length    int         `json:"length"`
}
