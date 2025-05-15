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
	FilePath string `json:"file_path"`
	Content  string `json:"content"`
}

// Chunk represents a chunk of content from a file
type Chunk struct {
	FilePath    string      `json:"file_path"`
	ContentType ContentType `json:"content_type"`
	ContentName string      `json:"content_name"`
	Language    string      `json:"language"`
	Content     string      `json:"content"`
	StartByte   int         `json:"start_byte"`
	Length      int         `json:"length"`
}
