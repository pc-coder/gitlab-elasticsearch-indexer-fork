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

		if i.bulk.NumberOfActions() >= i.bulkSize {
			if err := i.Flush(); err != nil {
				return err
			}
		}
	}

	// Flush remaining chunks
	return i.Flush()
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

	// Collect and stream successful chunks
	successRecords := make([]streamer.Record, 0, len(resp.Succeeded()))
	for _, item := range resp.Succeeded() {
		successRecords = append(successRecords, &streamer.IndexedChunkInfo{
			ID: item.Id,
		})
	}

	if err := i.streamer.Stream(successRecords); err != nil {
		slog.Error("failed to stream successful chunks", "count", len(successRecords), "error", err)
	}

	// Manage failures. TODO: https://gitlab.com/gitlab-org/gitlab/-/issues/548766
	if resp.Errors {
		return fmt.Errorf("bulk operation completed with %d errors", len(resp.Failed()))
	}

	// Reset bulk for next batch
	i.bulk = i.esClient.Client.Bulk().Index(i.indexName)

	return nil
}

func (i *Indexer) Close() error {
	if err := i.Flush(); err != nil {
		return fmt.Errorf("failed to flush on close: %w", err)
	}

	return nil
}
