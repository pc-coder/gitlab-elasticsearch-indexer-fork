package client_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/client"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
)

func TestNewOpenSearchClient(t *testing.T) {
	t.Parallel()

	// Test with empty URL list
	conn := types.OpenSearchConnection{
		URL: []string{},
	}
	osClient := client.NewOpenSearchClient(conn)
	require.NotNil(t, osClient)
	require.Equal(t, conn, osClient.Conn)

	// Test with single URL
	conn = types.OpenSearchConnection{
		URL: []string{"http://localhost:9200"},
	}
	osClient = client.NewOpenSearchClient(conn)
	require.NotNil(t, osClient)
	require.Equal(t, conn, osClient.Conn)

	// Test with multiple URLs
	conn = types.OpenSearchConnection{
		URL: []string{"http://os1:9200", "http://os2:9200", "http://os3:9200"},
	}
	osClient = client.NewOpenSearchClient(conn)
	require.NotNil(t, osClient)
	require.Equal(t, conn, osClient.Conn)
}

func TestOpenSearchClientConnect(t *testing.T) {
	t.Parallel()

	conn := types.OpenSearchConnection{
		URL: []string{"http://localhost:9200"},
	}
	osClient := client.NewOpenSearchClient(conn)
	require.NotNil(t, osClient)

	ctx := context.Background()
	err := osClient.Connect(ctx)
	require.NoError(t, err)
}
