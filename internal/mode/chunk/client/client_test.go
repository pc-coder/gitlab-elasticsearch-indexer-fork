package client_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/client"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
)

func TestNewClient(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		connection     types.Connection
		expectedClient string
		expectError    bool
	}{
		{
			name:           "postgresql connection",
			connection:     types.PostgreSQLConnection{Host: "localhost"},
			expectedClient: "*client.PostgreSQLClient",
			expectError:    false,
		},
		{
			name:           "elasticsearch connection",
			connection:     types.ElasticsearchConnection{URL: []string{"http://localhost:9200"}},
			expectedClient: "*client.ElasticsearchClient",
			expectError:    false,
		},
		{
			name:           "opensearch connection",
			connection:     types.OpenSearchConnection{URL: []string{"http://localhost:9200"}},
			expectedClient: "*client.OpenSearchClient",
			expectError:    false,
		},
		{
			name:           "unknown adapter",
			connection:     MockConnection{AdapterType: "unknown"},
			expectedClient: "",
			expectError:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, err := client.NewClient(tc.connection)

			if tc.expectError {
				require.Error(t, err)
				require.Nil(t, c)
				require.Contains(t, err.Error(), "unknown adapter type")
			} else {
				require.NoError(t, err)
				require.NotNil(t, c)
				require.Equal(t, tc.expectedClient, fmt.Sprintf("%T", c))
			}
		})
	}
}

func TestConnect(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		connection  types.Connection
		expectError bool
	}{
		{
			name:        "postgresql connection",
			connection:  types.PostgreSQLConnection{Host: "localhost"},
			expectError: false,
		},
		{
			name:        "opensearch connection",
			connection:  types.OpenSearchConnection{URL: []string{"http://localhost:9200"}},
			expectError: false,
		},
		{
			name:        "unknown adapter",
			connection:  MockConnection{AdapterType: "unknown"},
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := client.Connect(context.Background(), tc.connection)

			if tc.expectError {
				require.Error(t, err)
				require.Contains(t, err.Error(), "unknown adapter type")
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// Mock client and connection

type MockClient struct {
	ConnectCalled bool
	ShouldError   bool
}

func (c *MockClient) Connect(ctx context.Context) error {
	c.ConnectCalled = true
	if c.ShouldError {
		return fmt.Errorf("mock connect error")
	}
	return nil
}

type MockConnection struct {
	AdapterType types.AdapterType
}

func (c MockConnection) GetAdapterType() types.AdapterType {
	return c.AdapterType
}
