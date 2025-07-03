// Package binary provides utilities for detecting binary content in data.
package binary

import (
	"bytes"
)

const (
	binarySearchLimit = 8 * 1024 // 8 KiB, same as git
)

// DetectBinary is used to filter out binary files (images, executables, etc.)
// since we only want to index text content. This checks whether the passed-in
// data contains a NUL byte. Only scan the start of large blobs. This is the
// same test performed by git to check text/binary.
func DetectBinary(data []byte) bool {
	searchLimit := binarySearchLimit
	if len(data) < searchLimit {
		searchLimit = len(data)
	}

	return bytes.Contains(data[:searchLimit], []byte{0})
}
