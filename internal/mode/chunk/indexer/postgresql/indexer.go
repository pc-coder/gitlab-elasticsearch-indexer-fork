package postgresql

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/chunker"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/indexer"
)

const (
	DefaultBulkSize = 1000
	// chunkColumns is the number of columns in the ChunkDocument INSERT statement.
	// Must be updated if columns are added or removed from the INSERT query.
	chunkColumns = 10
)

type Client interface {
	Pool() *pgxpool.Pool
}

type Indexer struct {
	pool        *pgxpool.Pool
	table       string
	bulkSize    int
	buffer      []indexer.ChunkDocument
	reindexing  bool
	partitionID uint16
}

func New(client Client, table string, bulkSize int, reindexing bool, partitionID uint16) (*Indexer, error) {
	pool := client.Pool()
	if pool == nil {
		return nil, fmt.Errorf("client not connected")
	}

	return &Indexer{
		pool:        pool,
		table:       table,
		bulkSize:    bulkSize,
		buffer:      make([]indexer.ChunkDocument, 0, bulkSize),
		reindexing:  reindexing,
		partitionID: partitionID,
	}, nil
}

func (i *Indexer) Index(ctx context.Context, projectID uint64, chunks []chunker.Chunk) ([]string, error) {
	slog.Debug("indexing chunks", "count", len(chunks), "projectID", projectID)

	var allIndexedChunkIDs []string
	orphanChunkIDs := make([]string, 0, len(chunks))
	orphanPaths := make([]string, 0, len(chunks))
	uniquePaths := make(map[string]struct{})

	for _, chunk := range chunks {
		doc := indexer.BuildChunkDocument(chunk, projectID, i.reindexing)

		if _, exists := uniquePaths[chunk.Path]; !exists {
			uniquePaths[chunk.Path] = struct{}{}
			orphanPaths = append(orphanPaths, chunk.Path)
		}
		orphanChunkIDs = append(orphanChunkIDs, doc.ID)

		i.buffer = append(i.buffer, doc)

		if len(i.buffer) >= i.bulkSize {
			ids, err := i.Flush(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to flush bulk operations: %w", err)
			}
			allIndexedChunkIDs = append(allIndexedChunkIDs, ids...)
		}
	}

	ids, err := i.Flush(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to flush remaining chunks: %w", err)
	}
	allIndexedChunkIDs = append(allIndexedChunkIDs, ids...)

	if len(orphanPaths) > 0 {
		err := i.deleteOrphanedChunks(ctx, projectID, orphanChunkIDs, orphanPaths)
		if err != nil {
			return nil, fmt.Errorf("failed to delete orphaned chunks: %w", err)
		}
	}

	return allIndexedChunkIDs, nil
}

// deleteOrphanedChunks removes chunks from modified files that are no longer in the current state
func (i *Indexer) deleteOrphanedChunks(ctx context.Context, projectID uint64, currentChunkIDs []string, paths []string) error {
	if len(currentChunkIDs) == 0 {
		return nil
	}

	query := fmt.Sprintf(`
		DELETE FROM %s
		WHERE project_id = $1
		AND partition_id = $2
		AND path = ANY($3)
		AND id NOT IN (SELECT unnest($4::text[]))`, pgx.Identifier{i.table}.Sanitize())

	result, err := i.pool.Exec(ctx, query, projectID, i.partitionID, paths, currentChunkIDs)
	if err != nil {
		return fmt.Errorf("failed to delete orphaned chunks: %w", err)
	}

	slog.Debug("deleted orphaned chunks", "deleted", result.RowsAffected())
	return nil
}

func (i *Indexer) DeletePaths(ctx context.Context, projectID uint64, paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	query := fmt.Sprintf(`
		DELETE FROM %s
		WHERE project_id = $1
		AND partition_id = $2
		AND path = ANY($3)`, pgx.Identifier{i.table}.Sanitize())

	result, err := i.pool.Exec(ctx, query, projectID, i.partitionID, paths)
	if err != nil {
		return fmt.Errorf("failed to delete paths: %w", err)
	}

	slog.Debug("deleted paths", "paths", paths, "deleted", result.RowsAffected())
	return nil
}

func (i *Indexer) Delete(ctx context.Context, projectID uint64) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE project_id = $1 AND partition_id = $2`, pgx.Identifier{i.table}.Sanitize())

	result, err := i.pool.Exec(ctx, query, projectID, i.partitionID)
	if err != nil {
		return fmt.Errorf("failed to delete project: %w", err)
	}

	slog.Info("deleted project", "project_id", projectID, "deleted", result.RowsAffected())
	return nil
}

func (i *Indexer) ResolveReindexing(ctx context.Context, projectID uint64) error {
	if !i.reindexing {
		return nil
	}

	slog.Debug("resolve_reindexing purging files not in reindex")

	deleteQuery := fmt.Sprintf(`
		DELETE FROM %s
		WHERE project_id = $1
		AND partition_id = $2
		AND reindexing = false`, pgx.Identifier{i.table}.Sanitize())

	deleteResult, err := i.pool.Exec(ctx, deleteQuery, projectID, i.partitionID)
	if err != nil {
		return fmt.Errorf("failed to purge files: %w", err)
	}

	slog.Info(
		"resolve_reindexing deleted documents",
		"deleted", deleteResult.RowsAffected(),
	)

	slog.Debug("resolve_reindexing set all documents back to reindexing=false")

	updateQuery := fmt.Sprintf(`
		UPDATE %s
		SET reindexing = false
		WHERE project_id = $1
		AND partition_id = $2`, pgx.Identifier{i.table}.Sanitize())

	updateResult, err := i.pool.Exec(ctx, updateQuery, projectID, i.partitionID)
	if err != nil {
		return fmt.Errorf("failed to update reindexing to false: %w", err)
	}

	slog.Info(
		"resolve_reindexing updated documents",
		"updated", updateResult.RowsAffected(),
	)

	return nil
}

func (i *Indexer) Flush(ctx context.Context) ([]string, error) {
	if len(i.buffer) == 0 {
		return nil, nil
	}

	slog.Debug("flushing bulk operations", "count", len(i.buffer), "table", i.table)

	uniqueDocs := make(map[string]indexer.ChunkDocument)
	for _, doc := range i.buffer {
		uniqueDocs[doc.ID] = doc
	}

	docs := make([]indexer.ChunkDocument, 0, len(uniqueDocs))
	for _, doc := range uniqueDocs {
		docs = append(docs, doc)
	}

	tx, err := i.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // Rollback is idempotent

	args := make([]interface{}, 0, len(docs)*chunkColumns)
	for _, doc := range docs {
		args = append(args,
			doc.ID,
			i.partitionID,
			doc.ProjectID,
			doc.Path,
			doc.Type,
			doc.Content,
			doc.Name,
			doc.Source,
			doc.Language,
			doc.Reindexing,
		)
	}

	valuesClauses := buildValuesPlaceholders(len(docs), chunkColumns)
	insertQuery := fmt.Sprintf(`
		INSERT INTO %s (id, partition_id, project_id, path, type, content, name, source, language, reindexing)
		VALUES %s
		ON CONFLICT (id, partition_id) DO UPDATE SET
			project_id = EXCLUDED.project_id,
			path = EXCLUDED.path,
			type = EXCLUDED.type,
			content = EXCLUDED.content,
			name = EXCLUDED.name,
			source = EXCLUDED.source,
			language = EXCLUDED.language,
			reindexing = EXCLUDED.reindexing`,
		pgx.Identifier{i.table}.Sanitize(),
		valuesClauses,
	)

	_, err = tx.Exec(ctx, insertQuery, args...)

	if err != nil {
		return nil, fmt.Errorf("failed to upsert chunks: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	successfulIDs := make([]string, 0, len(docs))
	for _, doc := range docs {
		successfulIDs = append(successfulIDs, doc.ID)
	}

	i.buffer = make([]indexer.ChunkDocument, 0, i.bulkSize)

	return successfulIDs, nil
}

func buildValuesPlaceholders(rowCount, colCount int) string {
	var sb strings.Builder
	for row := 0; row < rowCount; row++ {
		if row > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString("(")
		for col := 0; col < colCount; col++ {
			if col > 0 {
				sb.WriteString(", ")
			}
			fmt.Fprintf(&sb, "$%d", row*colCount+col+1)
		}
		sb.WriteString(")")
	}
	return sb.String()
}

func (i *Indexer) Close(ctx context.Context) error {
	_, err := i.Flush(ctx)
	if err != nil {
		return fmt.Errorf("failed to flush on close: %w", err)
	}

	return nil
}
