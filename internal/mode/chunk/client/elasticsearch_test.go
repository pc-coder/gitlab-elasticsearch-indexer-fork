package client_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/client"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
)

func TestNewElasticsearchClient(t *testing.T) {
	t.Parallel()

	// Test with empty URL list
	conn := types.ElasticsearchConnection{
		URL: []string{},
	}
	esClient := client.NewElasticsearchClient(conn)
	require.NotNil(t, esClient)
	require.Equal(t, conn, esClient.Conn)

	// Test with single URL
	conn = types.ElasticsearchConnection{
		URL: []string{"http://localhost:9200"},
	}
	esClient = client.NewElasticsearchClient(conn)
	require.NotNil(t, esClient)
	require.Equal(t, conn, esClient.Conn)

	// Test with multiple URLs
	conn = types.ElasticsearchConnection{
		URL: []string{"http://es1:9200", "http://es2:9200", "http://es3:9200"},
	}
	esClient = client.NewElasticsearchClient(conn)
	require.NotNil(t, esClient)
	require.Equal(t, conn, esClient.Conn)
}

func TestElasticsearchClientConnect(t *testing.T) {
	t.Run("invalid URL should fail", func(t *testing.T) {
		t.Parallel()

		conn := types.ElasticsearchConnection{
			URL: []string{"http://nonexistent-elasticsearch:9200"},
		}
		esClient := client.NewElasticsearchClient(conn)

		// Use a short timeout to avoid long test runs for failed connections
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		err := esClient.Connect(ctx)
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to create Elasticsearch client")
	})

	t.Run("empty URL list should fail", func(t *testing.T) {
		t.Parallel()

		conn := types.ElasticsearchConnection{
			URL: []string{},
		}
		esClient := client.NewElasticsearchClient(conn)

		ctx := context.Background()
		err := esClient.Connect(ctx)
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to create Elasticsearch client: no URLs provided")
	})
}
