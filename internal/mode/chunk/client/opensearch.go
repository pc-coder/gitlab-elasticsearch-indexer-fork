package client

import (
	"context"
	"log/slog"

	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
)

type OpenSearchClient struct {
	Conn types.OpenSearchConnection
}

func NewOpenSearchClient(conn types.OpenSearchConnection) *OpenSearchClient {
	return &OpenSearchClient{
		Conn: conn,
	}
}

func (c *OpenSearchClient) Connect(ctx context.Context) error {
	slog.Debug("connecting to OpenSearch")

	return nil
}
