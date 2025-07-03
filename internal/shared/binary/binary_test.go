package binary

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDetectBinary(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		data     []byte
		expected bool
	}{
		{
			name:     "empty data",
			data:     []byte{},
			expected: false,
		},
		{
			name:     "single null byte",
			data:     []byte{0},
			expected: true,
		},
		{
			name:     "plain text",
			data:     []byte("Hello, World!"),
			expected: false,
		},
		{
			name:     "utf8 with special characters",
			data:     []byte("Hello 世界! 🌍 Ñoël"),
			expected: false,
		},
		{
			name:     "null byte at start",
			data:     []byte{0, 'a', 'b', 'c'},
			expected: true,
		},
		{
			name:     "null byte in middle",
			data:     []byte("Hello\x00World"),
			expected: true,
		},
		{
			name:     "null byte at end within limit",
			data:     []byte("Hello World\x00"),
			expected: true,
		},
		{
			name:     "null byte at search limit boundary",
			data:     append(bytes.Repeat([]byte("a"), binarySearchLimit-1), 0),
			expected: true,
		},
		{
			name:     "null byte beyond search limit",
			data:     append(bytes.Repeat([]byte("a"), binarySearchLimit), 0),
			expected: false,
		},
		{
			name:     "large file without null bytes",
			data:     bytes.Repeat([]byte("text"), 3*1024), // 12KB of text
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := DetectBinary(tt.data)
			require.Equal(t, tt.expected, result)
		})
	}
}

func TestDetectBinarySearchLimit(t *testing.T) {
	t.Parallel()

	require.Equal(t, 8*1024, binarySearchLimit, "binarySearchLimit should be 8KB")
}
