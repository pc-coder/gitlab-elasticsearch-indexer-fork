package client

import (
	"context"
	"log/slog"

	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
)

type PostgreSQLClient struct {
	Conn types.PostgreSQLConnection
}

func NewPostgreSQLClient(conn types.PostgreSQLConnection) *PostgreSQLClient {
	return &PostgreSQLClient{
		Conn: conn,
	}
}

func (c *PostgreSQLClient) Connect(ctx context.Context) error {
	slog.Debug("connecting to PostgreSQL",
		"host", c.Conn.Host,
		"port", c.Conn.Port,
		"database", c.Conn.Database,
	)

	return nil
}
