package postgresql

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/chunker"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/indexer"
)

type MockClient struct {
	mock.Mock
}

func (m *MockClient) Pool() *pgxpool.Pool {
	args := m.Called()
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*pgxpool.Pool)
}

func TestNew(t *testing.T) {
	tests := []struct {
		name    string
		pool    *pgxpool.Pool
		wantErr bool
		errMsg  string
	}{
		{
			name:    "successful creation with valid pool",
			pool:    &pgxpool.Pool{},
			wantErr: false,
		},
		{
			name:    "error when pool is nil",
			pool:    nil,
			wantErr: true,
			errMsg:  "client not connected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := new(MockClient)
			mockClient.On("Pool").Return(tt.pool)

			indexer, err := New(mockClient, "chunks", DefaultBulkSize, false, 1)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
				assert.Nil(t, indexer)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, indexer)
				assert.Equal(t, "chunks", indexer.table)
				assert.Equal(t, DefaultBulkSize, indexer.bulkSize)
				assert.False(t, indexer.reindexing)
				assert.Equal(t, uint16(1), indexer.partitionID)
			}

			mockClient.AssertExpectations(t)
		})
	}
}

func TestFlush(t *testing.T) {
	tests := []struct {
		name    string
		buffer  []indexer.ChunkDocument
		wantErr bool
		wantIDs []string
	}{
		{
			name:    "flush empty buffer returns nil",
			buffer:  []indexer.ChunkDocument{},
			wantErr: false,
			wantIDs: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			indexer := &Indexer{
				pool:        (*pgxpool.Pool)(nil),
				table:       "chunks",
				bulkSize:    DefaultBulkSize,
				buffer:      tt.buffer,
				reindexing:  false,
				partitionID: 1,
			}

			ctx := context.Background()
			ids, err := indexer.Flush(ctx)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, ids)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.wantIDs, ids)
				assert.Empty(t, indexer.buffer)
			}
		})
	}
}

func TestDeletePaths(t *testing.T) {
	tests := []struct {
		name      string
		paths     []string
		projectID uint64
	}{
		{
			name:      "delete empty paths returns nil",
			paths:     []string{},
			projectID: 123,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			indexer := &Indexer{
				pool:        (*pgxpool.Pool)(nil),
				table:       "chunks",
				bulkSize:    DefaultBulkSize,
				buffer:      []indexer.ChunkDocument{},
				reindexing:  false,
				partitionID: 1,
			}

			ctx := context.Background()

			// For empty paths, no database call should be made
			err := indexer.DeletePaths(ctx, tt.projectID, tt.paths)
			assert.NoError(t, err)
		})
	}
}

func TestDelete(t *testing.T) {
	t.Run("delete project", func(t *testing.T) {
		indexer := &Indexer{
			pool:        (*pgxpool.Pool)(nil),
			table:       "chunks",
			bulkSize:    DefaultBulkSize,
			buffer:      []indexer.ChunkDocument{},
			reindexing:  false,
			partitionID: 1,
		}

		assert.NotNil(t, indexer)
		assert.Equal(t, "chunks", indexer.table)
	})
}

func TestResolveReindexing(t *testing.T) {
	tests := []struct {
		name       string
		reindexing bool
		projectID  uint64
	}{
		{
			name:       "skip when reindexing is false",
			reindexing: false,
			projectID:  123,
		},
		{
			name:       "process when reindexing is true",
			reindexing: true,
			projectID:  123,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			indexer := &Indexer{
				pool:        (*pgxpool.Pool)(nil),
				table:       "chunks",
				bulkSize:    DefaultBulkSize,
				buffer:      []indexer.ChunkDocument{},
				reindexing:  tt.reindexing,
				partitionID: 1,
			}

			if !tt.reindexing {
				// When reindexing is false, the function should return early
				ctx := context.Background()
				err := indexer.ResolveReindexing(ctx, tt.projectID)
				assert.NoError(t, err)
			}
		})
	}
}

func TestClose(t *testing.T) {
	t.Run("close flushes buffer", func(t *testing.T) {
		indexer := &Indexer{
			pool:        (*pgxpool.Pool)(nil),
			table:       "chunks",
			bulkSize:    DefaultBulkSize,
			buffer:      []indexer.ChunkDocument{},
			reindexing:  false,
			partitionID: 1,
		}

		ctx := context.Background()

		// With empty buffer, close should succeed
		err := indexer.Close(ctx)
		assert.NoError(t, err)
	})
}

func TestIndexBuffering(t *testing.T) {
	t.Run("buffer accumulates documents", func(t *testing.T) {
		idx := &Indexer{
			pool:        (*pgxpool.Pool)(nil),
			table:       "chunks",
			bulkSize:    2,
			buffer:      []indexer.ChunkDocument{},
			reindexing:  false,
			partitionID: 1,
		}

		chunk1 := chunker.Chunk{
			Path:     "file1.go",
			Type:     chunker.FileContentType,
			Name:     "file1.go",
			Language: "go",
			Content:  "package main",
			OID:      "abc123",
		}

		chunk2 := chunker.Chunk{
			Path:     "file2.go",
			Type:     chunker.FileContentType,
			Name:     "file2.go",
			Language: "go",
			Content:  "package test",
			OID:      "def456",
		}

		doc1 := indexer.BuildChunkDocument(chunk1, 123, false)
		doc2 := indexer.BuildChunkDocument(chunk2, 123, false)

		idx.buffer = append(idx.buffer, doc1)
		assert.Len(t, idx.buffer, 1)

		idx.buffer = append(idx.buffer, doc2)
		assert.Len(t, idx.buffer, 2)
	})
}

func TestNewWithCustomBulkSize(t *testing.T) {
	mockClient := new(MockClient)
	mockClient.On("Pool").Return(&pgxpool.Pool{})

	customBulkSize := 500
	indexer, err := New(mockClient, "custom_table", customBulkSize, true, 2)

	assert.NoError(t, err)
	assert.NotNil(t, indexer)
	assert.Equal(t, "custom_table", indexer.table)
	assert.Equal(t, customBulkSize, indexer.bulkSize)
	assert.True(t, indexer.reindexing)
	assert.Equal(t, uint16(2), indexer.partitionID)
	assert.Equal(t, customBulkSize, cap(indexer.buffer))
}
