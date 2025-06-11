package elasticsearch

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/olivere/elastic/v7"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/chunker"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/client/elasticsearch"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/indexer"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk/streamer"
)

const (
	DefaultBulkSize = 1000
)

type Indexer struct {
	esClient  *elasticsearch.ElasticsearchClient
	indexName string
	bulkSize  int
	bulk      *elastic.BulkService
	streamer  *streamer.Streamer
}

func New(esClient *elasticsearch.ElasticsearchClient, indexName string, bulkSize int, streamer *streamer.Streamer) (*Indexer, error) {
	if bulkSize <= 0 {
		bulkSize = DefaultBulkSize
	}

	if esClient.Client == nil {
		return nil, fmt.Errorf("elasticsearch client not connected")
	}

	return &Indexer{
		esClient:  esClient,
		indexName: indexName,
		bulkSize:  bulkSize,
		bulk:      esClient.Client.Bulk().Index(indexName),
		streamer:  streamer,
	}, nil
}

func (i *Indexer) Index(projectID uint64, chunks []chunker.Chunk) error {
	slog.Debug("indexing chunks", "count", len(chunks), "projectID", projectID)

	for _, chunk := range chunks {
		doc := indexer.BuildChunkDocument(chunk, projectID)

		req := elastic.NewBulkUpdateRequest().
			Id(doc.ID).
			Doc(doc).
			DocAsUpsert(true).
			DetectNoop(true)

		i.bulk.Add(req)

		if err := i.streamer.StreamSingle(&streamer.IndexedChunkInfo{ID: doc.ID}); err != nil {
			return fmt.Errorf("failed to stream chunk ID %s: %w", doc.ID, err)
		}

		if i.bulk.NumberOfActions() >= i.bulkSize {
			if err := i.Flush(); err != nil {
				return err
			}
		}
	}

	return nil
}

func (i *Indexer) Flush() error {
	if i.bulk.NumberOfActions() == 0 {
		return nil
	}

	slog.Debug("flushing bulk operations", "count", i.bulk.NumberOfActions(), "index", i.indexName)

	resp, err := i.bulk.Do(context.TODO())
	if err != nil {
		return fmt.Errorf("failed to execute bulk operation: %w", err)
	}

	if resp.Errors {
		failedCount := 0

		for _, item := range resp.Failed() {
			failedCount++

			slog.Error("bulk operation failed",
				"id", item.Id,
				"index", item.Index,
				"status", item.Status,
				"error", item.Error.Reason,
			)

			// Limit logging to prevent overwhelming logs
			if failedCount >= 10 {
				slog.Error("additional bulk errors omitted", "count", len(resp.Failed())-10)
				break
			}
		}
		return fmt.Errorf("bulk operation completed with %d errors", len(resp.Failed()))
	}

	slog.Debug("bulk operation successful", "indexed", len(resp.Succeeded()))

	// Reset the bulk service for the next batch
	i.bulk = i.esClient.Client.Bulk().Index(i.indexName)

	return nil
}

func (i *Indexer) Close() error {
	if err := i.Flush(); err != nil {
		return err
	}

	return nil
}
