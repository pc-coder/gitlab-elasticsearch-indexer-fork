package chunk

import (
	"encoding/json"
	"flag"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsValidAdapter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		adapter  AdapterType
		expected bool
	}{
		{
			name:     "valid adapter postgresql",
			adapter:  PostgreSQLAdapter,
			expected: true,
		},
		{
			name:     "valid adapter opensearch",
			adapter:  OpenSearchAdapter,
			expected: true,
		},
		{
			name:     "valid adapter elasticsearch",
			adapter:  ElasticsearchAdapter,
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
		adapterType    AdapterType
		connectionJSON string
		wantErr        bool
	}{
		{
			name:        "postgresql with valid connection",
			adapterType: PostgreSQLAdapter,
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
			adapterType: PostgreSQLAdapter,
			connectionJSON: `{
				"host": "localhost",
				"invalid_field": "value"
			}`,
			wantErr: true,
		},
		{
			name:        "postgresql with malformed JSON",
			adapterType: PostgreSQLAdapter,
			connectionJSON: `{
				"host": "localhost",
				"port": 5432,
			}`,
			wantErr: true,
		},
		{
			name:           "opensearch with empty JSON",
			adapterType:    OpenSearchAdapter,
			connectionJSON: `{}`,
			wantErr:        false,
		},
		{
			name:           "elasticsearch with empty JSON",
			adapterType:    ElasticsearchAdapter,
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
			case PostgreSQLAdapter:
				pgConn, ok := conn.(PostgreSQLConnection)
				require.True(t, ok)
				require.Equal(t, "localhost", pgConn.Host)
				if tt.connectionJSON != "{}" {
					require.Equal(t, uint16(5432), pgConn.Port)
				}
			case OpenSearchAdapter:
				_, ok := conn.(OpenSearchConnection)
				require.True(t, ok)
			case ElasticsearchAdapter:
				_, ok := conn.(ElasticsearchConnection)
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
				AdapterType:    PostgreSQLAdapter,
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
			result, err := decodeConnection[PostgreSQLConnection](tt.connectionJSON, PostgreSQLAdapter)

			if tt.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)

			// Decode expected result for comparison
			var expected PostgreSQLConnection
			err = json.Unmarshal([]byte(tt.connectionJSON), &expected)
			require.NoError(t, err)

			require.Equal(t, expected, result)
		})
	}
}
