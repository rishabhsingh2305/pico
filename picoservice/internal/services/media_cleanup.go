package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"picoservice/internal/dao"
	"picoservice/internal/entities"
)

// MediaCleanupResult summarizes one cleanup run.
type MediaCleanupResult struct {
	Expired  int
	Pending  int
	Deleting int
	Deleted  int
	Failed   int
}

// MediaCleanupJob deletes expired media, abandoned uploads, and records whose
// previous deletion attempt failed. Every step is idempotent.
type MediaCleanupJob struct {
	store     dao.MediaDAO
	deleter   *MediaDeleter
	now       func() time.Time
	batchSize int
	maxItems  int
}

// NewMediaCleanupJob returns a cleanup job with bounded work per run.
func NewMediaCleanupJob(store dao.MediaDAO, deleter *MediaDeleter, now func() time.Time) *MediaCleanupJob {
	if now == nil {
		now = time.Now
	}
	return &MediaCleanupJob{
		store:     store,
		deleter:   deleter,
		now:       now,
		batchSize: mediaCleanupBatch,
		maxItems:  mediaCleanupMax,
	}
}

// Run processes one bounded batch of due media. Per-item failures are returned
// so the caller can log them and let the scheduled invocation retry.
func (j *MediaCleanupJob) Run(ctx context.Context) (MediaCleanupResult, error) {
	now := j.now().UTC()
	var result MediaCleanupResult
	var errs []error

	j.runExpired(ctx, now, &result, &errs)
	j.runPending(ctx, now, &result, &errs)
	j.runDeleting(ctx, now, &result, &errs)

	return result, errors.Join(errs...)
}

func (j *MediaCleanupJob) runExpired(ctx context.Context, now time.Time, result *MediaCleanupResult, errs *[]error) {
	for j.total(result) < j.maxItems {
		limit := j.remaining(result)
		if limit <= 0 {
			return
		}
		items, err := j.store.ListExpired(ctx, now, limit)
		if err != nil {
			*errs = append(*errs, err)
			return
		}
		if len(items) == 0 {
			return
		}

		progressed := false
		for _, media := range items {
			result.Expired++
			if j.deleteOne(ctx, media, now, result, errs) {
				progressed = true
			}
		}
		if !progressed {
			return
		}
	}
}

func (j *MediaCleanupJob) runPending(ctx context.Context, now time.Time, result *MediaCleanupResult, errs *[]error) {
	before := now.Add(-mediaPendingTTL)
	for j.total(result) < j.maxItems {
		limit := j.remaining(result)
		if limit <= 0 {
			return
		}
		items, err := j.store.ListStalePending(ctx, before, limit)
		if err != nil {
			*errs = append(*errs, err)
			return
		}
		if len(items) == 0 {
			return
		}

		progressed := false
		for _, media := range items {
			result.Pending++
			if j.deleteOne(ctx, media, now, result, errs) {
				progressed = true
			}
		}
		if !progressed {
			return
		}
	}
}

func (j *MediaCleanupJob) runDeleting(ctx context.Context, now time.Time, result *MediaCleanupResult, errs *[]error) {
	limit := j.remaining(result)
	if limit <= 0 {
		return
	}
	items, err := j.store.ListDeleting(ctx, limit)
	if err != nil {
		*errs = append(*errs, err)
		return
	}
	for _, media := range items {
		result.Deleting++
		j.deleteOne(ctx, media, now, result, errs)
	}
}

// deleteOne returns true when the record was claimed or was already gone. A
// false return means the database claim failed and retrying the same batch
// immediately would not make progress.
func (j *MediaCleanupJob) deleteOne(ctx context.Context, media entities.Media, now time.Time, result *MediaCleanupResult, errs *[]error) bool {
	claimed, err := j.store.SetDeleting(ctx, media.OrgID, media.ID, now)
	if err != nil {
		if errors.Is(err, entities.ErrMediaNotFound) {
			return true
		}
		*errs = append(*errs, fmt.Errorf("media %s (org %s): %w", media.ID, media.OrgID, err))
		result.Failed++
		return false
	}
	if err := j.deleter.Delete(ctx, claimed); err != nil {
		*errs = append(*errs, fmt.Errorf("media %s (org %s): %w", media.ID, media.OrgID, err))
		result.Failed++
		return true
	}
	result.Deleted++
	return true
}

func (j *MediaCleanupJob) remaining(result *MediaCleanupResult) int {
	remaining := j.maxItems - j.total(result)
	if remaining > j.batchSize {
		remaining = j.batchSize
	}
	return remaining
}

func (j *MediaCleanupJob) total(result *MediaCleanupResult) int {
	return result.Expired + result.Pending + result.Deleting
}
