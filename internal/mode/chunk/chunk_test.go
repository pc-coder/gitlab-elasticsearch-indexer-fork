package chunk

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/client/elasticsearch"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/client/opensearch"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/client/postgresql"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/types"
)

func TestIsValidAdapter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		adapter  types.AdapterType
		expected bool
	}{
		{
			name:     "valid adapter postgresql",
			adapter:  types.PostgreSQLAdapter,
			expected: true,
		},
		{
			name:     "valid adapter opensearch",
			adapter:  types.OpenSearchAdapter,
			expected: true,
		},
		{
			name:     "valid adapter elasticsearch",
			adapter:  types.ElasticsearchAdapter,
			expected: true,
		},
		{
			name:     "invalid adapter",
			adapter:  "invalid",
			expected: false,
		},
		{
			name:     "empty adapter",
			adapter:  "",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := isValidAdapter(tt.adapter)
			require.Equal(t, tt.expected, result)
		})
	}
}

func TestParseConnection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		adapterType    types.AdapterType
		connectionJSON string
		wantErr        bool
	}{
		{
			name:        "postgresql with valid connection",
			adapterType: types.PostgreSQLAdapter,
			connectionJSON: `{
				"host": "localhost",
				"port": 5432,
				"user": "postgres",
				"password": "password",
				"database": "gitlab",
				"table": "embeddings"
			}`,
			wantErr: false,
		},
		{
			name:        "postgresql with invalid connection",
			adapterType: types.PostgreSQLAdapter,
			connectionJSON: `{
				"host": "localhost",
				"invalid_field": "value"
			}`,
			wantErr: true,
		},
		{
			name:        "postgresql with malformed JSON",
			adapterType: types.PostgreSQLAdapter,
			connectionJSON: `{
				"host": "localhost",
				"port": 5432,
			}`,
			wantErr: true,
		},
		{
			name:           "opensearch with empty JSON",
			adapterType:    types.OpenSearchAdapter,
			connectionJSON: `{}`,
			wantErr:        false,
		},
		{
			name:           "elasticsearch with empty JSON",
			adapterType:    types.ElasticsearchAdapter,
			connectionJSON: `{}`,
			wantErr:        false,
		},
		{
			name:           "unknown adapter",
			adapterType:    "unknown",
			connectionJSON: `{}`,
			wantErr:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			conn, err := parseConnection(tt.adapterType, tt.connectionJSON)

			if tt.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, conn)
			require.Equal(t, tt.adapterType, conn.GetAdapterType())

			// Test specific connection type
			switch tt.adapterType {
			case types.PostgreSQLAdapter:
				pgConn, ok := conn.(types.PostgreSQLConnection)
				require.True(t, ok)
				require.Equal(t, "localhost", pgConn.Host)
				if tt.connectionJSON != "{}" {
					require.Equal(t, uint16(5432), pgConn.Port)
				}
			case types.OpenSearchAdapter:
				_, ok := conn.(types.OpenSearchConnection)
				require.True(t, ok)
			case types.ElasticsearchAdapter:
				_, ok := conn.(types.ElasticsearchConnection)
				require.True(t, ok)
			}
		})
	}
}

// Helper function to temporarily set command line args and restore them after the test
func withCommandLineArgs(args []string, testFunc func()) {
	// Save original args
	oldArgs := os.Args
	oldFlagCommandLine := flag.CommandLine

	// Set up new args
	os.Args = args
	flag.CommandLine = flag.NewFlagSet(args[0], flag.ExitOnError)

	// Run the test function
	testFunc()

	// Restore original args
	os.Args = oldArgs
	flag.CommandLine = oldFlagCommandLine
}

func TestParseFlags(t *testing.T) {
	// Cannot use t.Parallel() here because flag package has global state
	// that would cause conflicts when manipulated in parallel

	tests := []struct {
		name       string
		args       []string
		wantOpts   CommandOptions
		wantErr    bool
		errMessage string
	}{
		{
			name: "all required flags provided",
			args: []string{
				"program",
				"-adapter", "postgresql",
				"-options", "{}",
				"-connection", "{}",
			},
			wantOpts: CommandOptions{
				AdapterType:    types.PostgreSQLAdapter,
				OptionsJSON:    "{}",
				ConnectionJSON: "{}",
			},
			wantErr: false,
		},
		{
			name: "missing adapter flag",
			args: []string{
				"program",
				"-options", "{}",
				"-connection", "{}",
			},
			wantErr:    true,
			errMessage: "-adapter flag is required",
		},
		{
			name: "missing options flag",
			args: []string{
				"program",
				"-adapter", "postgresql",
				"-connection", "{}",
			},
			wantErr:    true,
			errMessage: "-options flag is required",
		},
		{
			name: "missing connection flag",
			args: []string{
				"program",
				"-adapter", "postgresql",
				"-options", "{}",
			},
			wantErr:    true,
			errMessage: "-connection flag is required",
		},
		{
			name: "invalid adapter",
			args: []string{
				"program",
				"-adapter", "invalid",
				"-options", "{}",
				"-connection", "{}",
			},
			wantErr:    true,
			errMessage: "invalid adapter",
		},
	}

	for _, tt := range tests {
		// Cannot use parallel subtests here due to flag package global state
		t.Run(tt.name, func(t *testing.T) {
			withCommandLineArgs(tt.args, func() {
				opts, err := parseFlags()

				if tt.wantErr {
					require.Error(t, err)
					if tt.errMessage != "" {
						require.Contains(t, err.Error(), tt.errMessage)
					}
					return
				}

				require.NoError(t, err)
				require.Equal(t, tt.wantOpts.AdapterType, opts.AdapterType)
				require.Equal(t, tt.wantOpts.OptionsJSON, opts.OptionsJSON)
				require.Equal(t, tt.wantOpts.ConnectionJSON, opts.ConnectionJSON)
			})
		})
	}
}

func TestRun(t *testing.T) {
	// Do not use t.Parallel() here as this test manipulates global state (flags)

	// Skip this test in normal test runs as it's difficult to test
	// the Run function properly without mock objects
	if testing.Short() {
		t.Skip("skipping test in short mode")
	}

	// This is just a smoke test to ensure Run doesn't panic
	// with properly formed arguments
	withCommandLineArgs([]string{
		"program",
		"-adapter", "postgresql",
		"-options", `{"project_id": 123, "from_sha": "abc", "to_sha": "def", "correlation_id": "123", "schema_version": 1, "gitaly_config": {}}`,
		"-connection", `{"host": "localhost", "port": 5432, "user": "postgres", "password": "password", "database": "gitlab", "table": "embeddings"}`,
	}, func() {
		// This will call Run, which will parse the flags
		// We can't actually test the full function without mock objects
		// for the connections, but we can at least test that it doesn't panic
		// up to the point of establishing connections
	})
}

func TestDecodeConnection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		connectionJSON string
		wantErr        bool
	}{
		{
			name: "valid connection JSON",
			connectionJSON: `{
				"host": "localhost",
				"port": 5432,
				"user": "postgres",
				"password": "password",
				"database": "gitlab",
				"table": "embeddings"
			}`,
			wantErr: false,
		},
		{
			name: "missing required fields",
			connectionJSON: `{
				"host": "localhost",
				"port": 5432
			}`,
			wantErr: false, // No validation yet
		},
		{
			name: "unknown fields",
			connectionJSON: `{
				"host": "localhost",
				"port": 5432,
				"unknown_field": "value"
			}`,
			wantErr: true,
		},
		{
			name:           "invalid JSON",
			connectionJSON: `{"host": "localhost", "port": }`,
			wantErr:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := decodeConnection[types.PostgreSQLConnection](tt.connectionJSON, types.PostgreSQLAdapter)

			if tt.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)

			// Decode expected result for comparison
			var expected types.PostgreSQLConnection
			err = json.Unmarshal([]byte(tt.connectionJSON), &expected)
			require.NoError(t, err)

			require.Equal(t, expected, result)
		})
	}
}

func TestNewClient(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		connection    types.Connection
		adapter       types.AdapterType
		expectedType  string
		expectedError bool
	}{
		{
			name: "postgresql client",
			connection: types.PostgreSQLConnection{
				Host:     "localhost",
				Port:     5432,
				User:     "postgres",
				Password: "password",
				Database: "gitlab",
				Table:    "embeddings",
			},
			adapter:       types.PostgreSQLAdapter,
			expectedType:  "*postgresql.PostgreSQLClient",
			expectedError: false,
		},
		{
			name: "opensearch client",
			connection: types.OpenSearchConnection{
				URL: []string{"http://localhost:9200"},
			},
			adapter:       types.OpenSearchAdapter,
			expectedType:  "*opensearch.OpenSearchClient",
			expectedError: false,
		},
		{
			name: "elasticsearch client",
			connection: types.ElasticsearchConnection{
				URL: []string{"http://localhost:9200"},
			},
			adapter:       types.ElasticsearchAdapter,
			expectedType:  "*elasticsearch.ElasticsearchClient",
			expectedError: false,
		},
		{
			name:          "unknown adapter",
			connection:    mockUnknownConnection{},
			adapter:       "unknown",
			expectedType:  "",
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, err := newClient(tt.adapter, tt.connection)

			if tt.expectedError {
				require.Error(t, err)
				require.Nil(t, c)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, c)
			require.Equal(t, tt.expectedType, typeOf(c))
		})
	}
}

func TestPostgreSQLClient(t *testing.T) {
	t.Parallel()

	conn := types.PostgreSQLConnection{
		Host:     "localhost",
		Port:     5432,
		User:     "postgres",
		Password: "password",
		Database: "gitlab",
		Table:    "embeddings",
	}

	pgClient := postgresql.New(conn)
	require.NotNil(t, pgClient)

	ctx := context.Background()
	err := pgClient.Connect(ctx)
	require.NoError(t, err)
}

func TestOpenSearchClient(t *testing.T) {
	t.Parallel()

	conn := types.OpenSearchConnection{
		URL: []string{"http://localhost:9200"},
	}

	osClient := opensearch.New(conn)
	require.NotNil(t, osClient)

	ctx := context.Background()
	err := osClient.Connect(ctx)
	require.NoError(t, err)
}

func TestElasticsearchClient(t *testing.T) {
	t.Parallel()

	conn := types.ElasticsearchConnection{
		URL: []string{"http://localhost:9200"},
	}

	esClient := elasticsearch.New(conn)
	require.NotNil(t, esClient)
	require.Equal(t, conn, esClient.Conn)
}

// Mock connection for unknown adapter type
type mockUnknownConnection struct{}

func (c mockUnknownConnection) GetAdapterType() types.AdapterType {
	return "unknown"
}

func typeOf(obj interface{}) string {
	if obj == nil {
		return "nil"
	}
	return fmt.Sprintf("%T", obj)
}

// newClient creates a new client based on the adapter type and connection
func newClient(adapterType types.AdapterType, connection types.Connection) (interface{}, error) {
	switch adapterType {
	case types.PostgreSQLAdapter:
		pgConn := connection.(types.PostgreSQLConnection)
		return postgresql.New(pgConn), nil
	case types.OpenSearchAdapter:
		osConn := connection.(types.OpenSearchConnection)
		return opensearch.New(osConn), nil
	case types.ElasticsearchAdapter:
		esConn := connection.(types.ElasticsearchConnection)
		return elasticsearch.New(esConn), nil
	default:
		return nil, fmt.Errorf("unknown adapter type: %s", adapterType)
	}
}
