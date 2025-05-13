package chunker

type ChunkOptions struct {
	ChunkSize uint16 `json:"chunk_size"`
}

type File struct {
	FilePath string `json:"file_path"`
	Content  string `json:"content"`
}

type Chunk struct {
	FilePath    string `json:"file_path"`
	ContentType string `json:"content_type"`
	ContentName string `json:"content_name"`
	Language    string `json:"language"`
	Content     string `json:"content"`
	StartByte   int    `json:"start_byte"`
	Length      int    `json:"length"`
}
