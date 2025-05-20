package client

import (
	"context"
	"fmt"

	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
)

// Client interface provides methods to interact with any type of database
type Client interface {
	Connect(ctx context.Context) error
}

// NewClient creates the appropriate client based on the connection type
func NewClient(conn types.Connection) (Client, error) {
	switch conn.GetAdapterType() {
	case types.PostgreSQLAdapter:
		pgConn := conn.(types.PostgreSQLConnection)
		return NewPostgreSQLClient(pgConn), nil
	case types.OpenSearchAdapter:
		osConn := conn.(types.OpenSearchConnection)
		return NewOpenSearchClient(osConn), nil
	case types.ElasticsearchAdapter:
		esConn := conn.(types.ElasticsearchConnection)
		return NewElasticsearchClient(esConn), nil
	default:
		return nil, fmt.Errorf("unknown adapter type: %s", conn.GetAdapterType())
	}
}

// Connect creates a client for the given connection and connects to the backend
func Connect(ctx context.Context, conn types.Connection) error {
	switch conn.GetAdapterType() {
	case types.PostgreSQLAdapter:
		pgConn := conn.(types.PostgreSQLConnection)
		pgClient := NewPostgreSQLClient(pgConn)

		return pgClient.Connect(ctx)
	case types.OpenSearchAdapter:
		osConn := conn.(types.OpenSearchConnection)
		osClient := NewOpenSearchClient(osConn)

		return osClient.Connect(ctx)
	case types.ElasticsearchAdapter:
		esConn := conn.(types.ElasticsearchConnection)
		esClient := NewElasticsearchClient(esConn)

		return esClient.Connect(ctx)
	default:
		return fmt.Errorf("unknown adapter type: %s", conn.GetAdapterType())
	}
}
