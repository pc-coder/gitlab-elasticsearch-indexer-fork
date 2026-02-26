package gitalytest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	gitalyClient "gitlab.com/gitlab-org/gitaly/v18/client"
	pb "gitlab.com/gitlab-org/gitaly/v18/proto/go/gitalypb"

	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/shared/gitaly"
)

type MockGitalyReader struct {
	bulkIndexFiles  []gitaly.File
	bulkDeletePaths []string
}

func NewMockGitalyReader(bulkIndexFiles []gitaly.File, bulkDeletePaths []string) *MockGitalyReader {
	return &MockGitalyReader{
		bulkIndexFiles:  bulkIndexFiles,
		bulkDeletePaths: bulkDeletePaths,
	}
}

func (gc *MockGitalyReader) Close() error {
	return nil
}

func (gc *MockGitalyReader) EachFileChangeBatched(ctx context.Context, bulkPut gitaly.BulkPutFunc, bulkDel gitaly.BulkDelFunc, indexBatchSize int) error {
	if err := bulkPut(ctx, gc.bulkIndexFiles); err != nil {
		return fmt.Errorf("bulkPut: %w", err)
	}

	if err := bulkDel(ctx, gc.bulkDeletePaths); err != nil {
		return fmt.Errorf("bulkDel: %w", err)
	}

	return nil
}

type gitalyConnectionInfo struct {
	Address string `json:"address"`
	Storage string `json:"storage"`
}

var (
	bundleOnce  sync.Once
	bundlePath  string
	bundleError error
)

func ParseGitalyConnectionInfo() (*gitalyConnectionInfo, error) {
	gci, exists := os.LookupEnv("GITALY_CONNECTION_INFO")
	if !exists {
		return nil, fmt.Errorf("GITALY_CONNECTION_INFO not set")
	}

	var connInfo gitalyConnectionInfo
	if err := json.Unmarshal([]byte(gci), &connInfo); err != nil {
		return nil, fmt.Errorf("parse GITALY_CONNECTION_INFO: %w", err)
	}

	return &connInfo, nil
}

func ensureTestBundle(ctx context.Context, headSHA string, testRepoURL string, gitalyConnInfo *gitalyConnectionInfo, bundleDir string) (string, error) {
	bundleOnce.Do(func() {
		if err := os.MkdirAll(bundleDir, 0750); err != nil {
			bundleError = fmt.Errorf("create bundle directory: %w", err)
			return
		}

		bundleFilePath := filepath.Join(bundleDir, fmt.Sprintf("test-bundle-%s.bundle", headSHA))

		if _, err := os.Stat(bundleFilePath); err == nil {
			bundlePath = bundleFilePath
			return
		}

		conn, err := gitalyClient.Dial(gitalyConnInfo.Address, gitalyClient.DefaultDialOpts)
		if err != nil {
			bundleError = fmt.Errorf("dial gitaly: %w", err)
			return
		}
		defer func() {
			if closeErr := conn.Close(); closeErr != nil && bundleError == nil {
				bundleError = fmt.Errorf("close gitaly connection: %w", closeErr)
			}
		}()

		repositoryClient := pb.NewRepositoryServiceClient(conn)
		tempRepoPath := fmt.Sprintf("test-bundle-temp-%s/gitlab-test.git", headSHA)
		tempRepo := &pb.Repository{
			StorageName:  gitalyConnInfo.Storage,
			RelativePath: tempRepoPath,
		}

		_, _ = repositoryClient.RemoveRepository(ctx, &pb.RemoveRepositoryRequest{
			Repository: tempRepo,
		})

		createReq := &pb.CreateRepositoryFromURLRequest{
			Repository: tempRepo,
			Url:        testRepoURL,
		}
		_, err = repositoryClient.CreateRepositoryFromURL(ctx, createReq)
		if err != nil {
			bundleError = fmt.Errorf("create temporary repository: %w", err)
			return
		}

		defer func() {
			_, _ = repositoryClient.RemoveRepository(ctx, &pb.RemoveRepositoryRequest{
				Repository: tempRepo,
			})
		}()

		bundleFile, err := os.Create(bundleFilePath) // #nosec G304 -- bundleFilePath is constructed internally
		if err != nil {
			bundleError = fmt.Errorf("create bundle file: %w", err)
			return
		}
		defer func() {
			if closeErr := bundleFile.Close(); closeErr != nil && bundleError == nil {
				bundleError = fmt.Errorf("close bundle file: %w", closeErr)
			}
			// Remove partial bundle file if there was an error
			if bundleError != nil {
				_ = os.Remove(bundleFilePath)
			}
		}()

		stream, err := repositoryClient.CreateBundle(ctx, &pb.CreateBundleRequest{
			Repository: tempRepo,
		})
		if err != nil {
			bundleError = fmt.Errorf("create bundle stream: %w", err)
			return
		}

		for {
			resp, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				bundleError = fmt.Errorf("receive bundle data: %w", err)
				return
			}
			if _, err := bundleFile.Write(resp.Data); err != nil {
				bundleError = fmt.Errorf("write bundle data: %w", err)
				return
			}
		}

		bundlePath = bundleFilePath
	})

	return bundlePath, bundleError
}

func uniqueTestRepoPath(t *testing.T, prefix string) string {
	testName := t.Name()
	testName = strings.ReplaceAll(testName, "/", "-")
	testName = strings.ReplaceAll(testName, " ", "_")

	return fmt.Sprintf("%s/%s.git", prefix, testName)
}

func createRepositoryFromBundle(ctx context.Context, t *testing.T, relativePath string, bundleFilePath string, gitalyConnInfo *gitalyConnectionInfo, glProjectPath string) {
	conn, err := gitalyClient.Dial(gitalyConnInfo.Address, gitalyClient.DefaultDialOpts)
	require.NoError(t, err)
	defer func() {
		require.NoError(t, conn.Close())
	}()

	repositoryClient := pb.NewRepositoryServiceClient(conn)
	repository := &pb.Repository{
		StorageName:   gitalyConnInfo.Storage,
		RelativePath:  relativePath,
		GlProjectPath: glProjectPath,
	}

	stream, err := repositoryClient.CreateRepositoryFromBundle(ctx)
	require.NoError(t, err)

	bundleFile, err := os.Open(bundleFilePath) // #nosec G304 -- bundleFilePath is constructed internally
	require.NoError(t, err)
	defer func() {
		require.NoError(t, bundleFile.Close())
	}()

	firstMessage := true
	buf := make([]byte, 32*1024)

	for {
		n, err := bundleFile.Read(buf)
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)

		req := &pb.CreateRepositoryFromBundleRequest{
			Data: buf[:n],
		}
		if firstMessage {
			req.Repository = repository
			firstMessage = false
		}

		require.NoError(t, stream.Send(req))
	}

	_, err = stream.CloseAndRecv()
	require.NoError(t, err)
}

func removeTestRepository(ctx context.Context, t *testing.T, relativePath string, gitalyConnInfo *gitalyConnectionInfo) {
	conn, err := gitalyClient.Dial(gitalyConnInfo.Address, gitalyClient.DefaultDialOpts)
	if err != nil {
		t.Logf("dial gitaly for cleanup: %v", err)
		return
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			t.Logf("close connection during cleanup: %v", closeErr)
		}
	}()

	repositoryClient := pb.NewRepositoryServiceClient(conn)
	repository := &pb.Repository{
		StorageName:  gitalyConnInfo.Storage,
		RelativePath: relativePath,
	}

	_, err = repositoryClient.RemoveRepository(ctx, &pb.RemoveRepositoryRequest{
		Repository: repository,
	})
	if err != nil {
		removeRepositoryStatus, ok := status.FromError(err)
		if !ok || removeRepositoryStatus.Code() != codes.NotFound {
			t.Logf("remove test repository %q: %v", relativePath, err)
		}
	}
}

func CreateTestRepository(ctx context.Context, t *testing.T, headSHA string, testRepoURL string, bundleDir string, repoPrefix string, glProjectPath string) string {
	connInfo, err := ParseGitalyConnectionInfo()
	require.NoError(t, err, "parse gitaly connection info")

	bundleFilePath, err := ensureTestBundle(ctx, headSHA, testRepoURL, connInfo, bundleDir)
	require.NoError(t, err, "ensure test bundle")

	relativePath := uniqueTestRepoPath(t, repoPrefix)
	createRepositoryFromBundle(ctx, t, relativePath, bundleFilePath, connInfo, glProjectPath)

	t.Cleanup(func() { //nolint:contextcheck // Use context.Background() for cleanup since test context may be cancelled
		removeTestRepository(context.Background(), t, relativePath, connInfo)
	})

	return relativePath
}

func WriteRef(ctx context.Context, t *testing.T, relativePath string, ref string, revision string) {
	connInfo, err := ParseGitalyConnectionInfo()
	require.NoError(t, err)

	conn, err := gitalyClient.Dial(connInfo.Address, gitalyClient.DefaultDialOpts)
	require.NoError(t, err)
	defer func() {
		require.NoError(t, conn.Close())
	}()

	repositoryClient := pb.NewRepositoryServiceClient(conn)
	repository := &pb.Repository{
		StorageName:  connInfo.Storage,
		RelativePath: relativePath,
	}

	writeHeadReq := &pb.WriteRefRequest{
		Repository: repository,
		Ref:        []byte(ref),
		Revision:   []byte(revision),
	}

	_, err = repositoryClient.WriteRef(ctx, writeHeadReq)
	require.NoError(t, err)
}
