package mediatest

import (
	"context"
	"errors"
	"testing"
	"time"

	"picoservice/internal/dao"
	"picoservice/internal/entities"
	"picoservice/internal/services"
)

type cleanupStore struct {
	expired  []entities.Media
	pending  []entities.Media
	deleting []entities.Media
	deleted  map[string]bool
	failSet  bool
}

func newCleanupStore() *cleanupStore {
	return &cleanupStore{deleted: map[string]bool{}}
}

func (s *cleanupStore) Insert(context.Context, entities.Media) (entities.Media, error) {
	return entities.Media{}, nil
}
func (s *cleanupStore) FindByID(context.Context, string, string) (entities.Media, error) {
	return entities.Media{}, entities.ErrMediaNotFound
}
func (s *cleanupStore) List(context.Context, dao.MediaFilter) ([]entities.Media, error) {
	return nil, nil
}
func (s *cleanupStore) Update(context.Context, string, string, dao.MediaUpdate) (entities.Media, error) {
	return entities.Media{}, nil
}
func (s *cleanupStore) ListExpired(_ context.Context, _ time.Time, limit int) ([]entities.Media, error) {
	return limited(s.expired, limit), nil
}
func (s *cleanupStore) ListStalePending(_ context.Context, _ time.Time, limit int) ([]entities.Media, error) {
	return limited(s.pending, limit), nil
}
func (s *cleanupStore) ListDeleting(_ context.Context, limit int) ([]entities.Media, error) {
	return limited(s.deleting, limit), nil
}

func (s *cleanupStore) SetDeleting(_ context.Context, orgID, id string, at time.Time) (entities.Media, error) {
	if s.failSet {
		return entities.Media{}, errors.New("database unavailable")
	}
	for _, list := range []*[]entities.Media{&s.expired, &s.pending} {
		for i, media := range *list {
			if media.ID == id && media.OrgID == orgID {
				media.Status = entities.MediaStatusDeleting
				media.UpdatedAt = at
				*list = append((*list)[:i], (*list)[i+1:]...)
				s.deleting = append(s.deleting, media)
				return media, nil
			}
		}
	}
	for _, media := range s.deleting {
		if media.ID == id && media.OrgID == orgID {
			return media, nil
		}
	}
	return entities.Media{}, entities.ErrMediaNotFound
}

func (s *cleanupStore) Delete(_ context.Context, id string) error {
	s.deleted[id] = true
	for i, media := range s.deleting {
		if media.ID == id {
			s.deleting = append(s.deleting[:i], s.deleting[i+1:]...)
			break
		}
	}
	return nil
}

func limited(items []entities.Media, limit int) []entities.Media {
	if limit <= 0 {
		return nil
	}
	if len(items) > limit {
		return items[:limit]
	}
	return items
}

func TestMediaCleanupDeletesAllCategories(t *testing.T) {
	store := newCleanupStore()
	store.expired = []entities.Media{{ID: "expired", OrgID: "org-1", ObjectKey: "key-1"}}
	store.pending = []entities.Media{{ID: "pending", OrgID: "org-1", ObjectKey: "key-2"}}
	store.deleting = []entities.Media{{ID: "deleting", OrgID: "org-1", ObjectKey: "key-3"}}

	objects := &fakeObjects{}
	purger := &fakePurger{}
	deleter := services.NewMediaDeleter(store, objects, purger, "https://media.example.com")
	job := services.NewMediaCleanupJob(store, deleter, func() time.Time { return time.Now().UTC() })

	result, err := job.Run(context.Background())
	if err != nil {
		t.Fatalf("run cleanup: %v", err)
	}
	if got, want := result.Deleted, 3; got != want {
		t.Fatalf("expected %d deleted, got %d", want, got)
	}
	if got, want := result.Failed, 0; got != want {
		t.Fatalf("expected no failures, got %d", got)
	}
	if objects.deleteAllCalls != 3 || len(purger.calls) != 3 {
		t.Fatalf("expected three object deletions and purges, got object=%d purge=%d", objects.deleteAllCalls, len(purger.calls))
	}
	for _, id := range []string{"expired", "pending", "deleting"} {
		if !store.deleted[id] {
			t.Fatalf("expected %s to be deleted", id)
		}
	}
}

func TestMediaCleanupLeavesFailedRecordsForRetry(t *testing.T) {
	store := newCleanupStore()
	store.expired = []entities.Media{{ID: "expired", OrgID: "org-1", ObjectKey: "key-1"}}

	objects := &fakeObjects{deleteErr: errors.New("b2 unavailable")}
	deleter := services.NewMediaDeleter(store, objects, &fakePurger{}, "https://media.example.com")
	job := services.NewMediaCleanupJob(store, deleter, func() time.Time { return time.Now().UTC() })

	result, err := job.Run(context.Background())
	if err == nil {
		t.Fatal("expected a cleanup error")
	}
	if result.Deleted != 0 || result.Failed == 0 {
		t.Fatalf("expected failed cleanup, got %+v", result)
	}
	if store.deleted["expired"] {
		t.Fatal("failed cleanup must not delete the record")
	}
	if len(store.deleting) != 1 {
		t.Fatalf("expected record to remain deleting, got %d", len(store.deleting))
	}
}

func TestMediaCleanupBoundedWork(t *testing.T) {
	store := newCleanupStore()
	for i := 0; i < 600; i++ {
		store.expired = append(store.expired, entities.Media{
			ID:        "media-" + time.Duration(i).String(),
			OrgID:     "org-1",
			ObjectKey: "key",
		})
	}

	objects := &fakeObjects{}
	deleter := services.NewMediaDeleter(store, objects, &fakePurger{}, "https://media.example.com")
	job := services.NewMediaCleanupJob(store, deleter, func() time.Time { return time.Now().UTC() })

	result, err := job.Run(context.Background())
	if err != nil {
		t.Fatalf("run cleanup: %v", err)
	}
	if got, want := result.Deleted, 500; got != want {
		t.Fatalf("expected %d deletions, got %d", want, got)
	}
	if got, want := len(store.expired), 100; got != want {
		t.Fatalf("expected %d remaining expired records, got %d", want, got)
	}
}
