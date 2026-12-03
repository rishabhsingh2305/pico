package mediatest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"picoservice/internal/dao"
	"picoservice/internal/entities"
	"picoservice/internal/services"
	"picoservice/internal/validation"
)

type fakeMediaStore struct {
	media       entities.Media
	found       bool
	inserted    entities.Media
	update      dao.MediaUpdate
	updateCalls int
	filter      dao.MediaFilter
	listItems   []entities.Media
	expired     []entities.Media
	pending     []entities.Media
	deleting    []entities.Media
	deletedID   string
	deletingID  string
}

func (s *fakeMediaStore) Insert(_ context.Context, media entities.Media) (entities.Media, error) {
	s.inserted = media
	if media.ID == "" {
		media.ID = "media-1"
	}
	s.media = media
	s.found = true
	return media, nil
}

func (s *fakeMediaStore) FindByID(_ context.Context, orgID, id string) (entities.Media, error) {
	if !s.found || s.media.ID != id || s.media.OrgID != orgID {
		return entities.Media{}, entities.ErrMediaNotFound
	}
	return s.media, nil
}

func (s *fakeMediaStore) List(_ context.Context, filter dao.MediaFilter) ([]entities.Media, error) {
	s.filter = filter
	return s.listItems, nil
}

func (s *fakeMediaStore) Update(_ context.Context, orgID, id string, update dao.MediaUpdate) (entities.Media, error) {
	s.update = update
	s.updateCalls++
	if !s.found || s.media.ID != id || s.media.OrgID != orgID {
		return entities.Media{}, entities.ErrMediaNotFound
	}
	if update.Name != nil {
		s.media.Name = *update.Name
	}
	if update.Tags != nil {
		s.media.Tags = *update.Tags
	}
	if update.Disposition != nil {
		s.media.Disposition = *update.Disposition
	}
	if update.Size != nil {
		s.media.Size = *update.Size
	}
	if update.ContentType != nil {
		s.media.ContentType = *update.ContentType
	}
	if update.Status != nil {
		s.media.Status = *update.Status
	}
	if update.ClearPending {
		s.media.PendingSize = nil
	}
	if update.PendingSize != nil {
		s.media.PendingSize = update.PendingSize
	}
	if update.ClearExpiry {
		s.media.ExpiresAt = nil
	}
	if update.ExpiresAt != nil {
		s.media.ExpiresAt = update.ExpiresAt
	}
	return s.media, nil
}

func (s *fakeMediaStore) SetDeleting(_ context.Context, orgID, id string, at time.Time) (entities.Media, error) {
	if !s.found || s.media.ID != id || s.media.OrgID != orgID {
		return entities.Media{}, entities.ErrMediaNotFound
	}
	s.deletingID = id
	s.media.Status = entities.MediaStatusDeleting
	s.media.UpdatedAt = at
	return s.media, nil
}

func (s *fakeMediaStore) ListExpired(_ context.Context, _ time.Time, limit int) ([]entities.Media, error) {
	s.filter.Limit = limit
	return s.expired, nil
}

func (s *fakeMediaStore) ListStalePending(_ context.Context, _ time.Time, limit int) ([]entities.Media, error) {
	s.filter.Limit = limit
	return s.pending, nil
}

func (s *fakeMediaStore) ListDeleting(_ context.Context, limit int) ([]entities.Media, error) {
	s.filter.Limit = limit
	return s.deleting, nil
}

func (s *fakeMediaStore) Delete(_ context.Context, id string) error {
	s.deletedID = id
	return nil
}

type fakeObjects struct {
	presignURL         string
	presignHeaders     map[string]string
	presignErr         error
	presignKey         string
	presignType        string
	presignSize        int64
	presignDisposition string
	copyCalls          int
	copyKey            string
	copyType           string
	copyDisposition    string
	copyErr            error
	headSize           int64
	headType           string
	headLastModified   time.Time
	headFound          bool
	headErr            error
	headCalls          int
	deleteAllCalls     int
	deleteCurrent      int
	deleteErr          error
}

func (o *fakeObjects) PresignUpload(_ context.Context, objectKey, contentType string, size int64, _ time.Duration, contentDisposition string) (string, map[string]string, time.Time, error) {
	o.presignKey = objectKey
	o.presignType = contentType
	o.presignSize = size
	o.presignDisposition = contentDisposition
	return o.presignURL, o.presignHeaders, time.Now().UTC().Add(time.Minute), o.presignErr
}

func (o *fakeObjects) CopyObjectMetadata(_ context.Context, objectKey, contentType, contentDisposition string) error {
	o.copyCalls++
	o.copyKey = objectKey
	o.copyType = contentType
	o.copyDisposition = contentDisposition
	return o.copyErr
}

func (o *fakeObjects) Head(context.Context, string) (int64, string, time.Time, bool, error) {
	o.headCalls++
	return o.headSize, o.headType, o.headLastModified, o.headFound, o.headErr
}

func (o *fakeObjects) DeleteAllVersions(context.Context, string) error {
	o.deleteAllCalls++
	return o.deleteErr
}

func (o *fakeObjects) DeleteCurrentVersion(context.Context, string) error {
	o.deleteCurrent++
	return o.deleteErr
}

type fakePurger struct {
	calls []string
	err   error
}

func (p *fakePurger) Purge(_ context.Context, target string) error {
	p.calls = append(p.calls, target)
	return p.err
}

func newMediaService(store *fakeMediaStore, objects *fakeObjects, purger *fakePurger) *services.MediaService {
	deleter := services.NewMediaDeleter(store, objects, purger, "https://media.example.com")
	return services.NewMediaService(store, objects, deleter, "https://media.example.com")
}

func TestCreateNormalizesTagsAndPresigns(t *testing.T) {
	store := &fakeMediaStore{}
	objects := &fakeObjects{
		presignURL:     "https://storage.example.com/upload",
		presignHeaders: map[string]string{"Content-Type": "video/mp4"},
	}
	service := newMediaService(store, objects, &fakePurger{})

	result, err := service.Create(context.Background(), services.CreateMediaInput{
		OrgID:       "org-1",
		UserID:      "user-1",
		Name:        "  Launch  ",
		ContentType: "video/mp4",
		Size:        1024,
		Tags:        []string{" MP4 ", "video", "VIDEO"},
	})
	if err != nil {
		t.Fatalf("create media: %v", err)
	}
	if got, want := result.Media.Name, "Launch"; got != want {
		t.Fatalf("expected name %q, got %q", want, got)
	}
	if got, want := result.Media.Status, entities.MediaStatusPending; got != want {
		t.Fatalf("expected status %q, got %q", want, got)
	}
	if got, want := result.Media.Tags, []string{"mp4", "video"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("expected tags %v, got %v", want, got)
	}
	if !strings.HasPrefix(result.Media.ObjectKey, "media/org-1/") {
		t.Fatalf("expected object key under org prefix, got %q", result.Media.ObjectKey)
	}
	if got, want := objects.presignKey, result.Media.ObjectKey; got != want {
		t.Fatalf("expected presign key %q, got %q", want, got)
	}
	if got, want := result.Upload.URL, "https://storage.example.com/upload"; got != want {
		t.Fatalf("expected upload URL %q, got %q", want, got)
	}
	if got, want := result.Media.Disposition, entities.MediaDispositionAuto; got != want {
		t.Fatalf("expected disposition %q, got %q", want, got)
	}
	if objects.presignDisposition != "" {
		t.Fatalf("expected no Content-Disposition for auto, got %q", objects.presignDisposition)
	}
	if !result.Media.Permanent() {
		t.Fatal("expected permanent media when expiresAt is omitted")
	}
}

func TestCreateAttachmentPresignsContentDisposition(t *testing.T) {
	store := &fakeMediaStore{}
	objects := &fakeObjects{presignURL: "https://storage.example.com/upload"}
	service := newMediaService(store, objects, &fakePurger{})

	result, err := service.Create(context.Background(), services.CreateMediaInput{
		OrgID:       "org-1",
		UserID:      "user-1",
		Name:        "folder/Quarterly Report.pdf",
		ContentType: "application/pdf",
		Size:        1024,
		Tags:        []string{"pdf", "document"},
		Disposition: entities.MediaDispositionAttachment,
	})
	if err != nil {
		t.Fatalf("create media: %v", err)
	}
	if got, want := result.Media.Disposition, entities.MediaDispositionAttachment; got != want {
		t.Fatalf("expected disposition %q, got %q", want, got)
	}
	want := `attachment; filename="Quarterly Report.pdf"; filename*=UTF-8''Quarterly%20Report.pdf`
	if got := objects.presignDisposition; got != want {
		t.Fatalf("expected Content-Disposition %q, got %q", want, got)
	}
}

func TestCreateValidation(t *testing.T) {
	service := newMediaService(&fakeMediaStore{}, &fakeObjects{}, &fakePurger{})
	past := time.Now().UTC().Add(-time.Hour)

	tests := []struct {
		name  string
		input services.CreateMediaInput
		field string
	}{
		{name: "missing name", input: services.CreateMediaInput{OrgID: "org-1", UserID: "user-1", ContentType: "text/html", Size: 1, Tags: []string{"html"}}, field: "name"},
		{name: "bad content type", input: services.CreateMediaInput{OrgID: "org-1", UserID: "user-1", Name: "x", ContentType: "not a type", Size: 1, Tags: []string{"html"}}, field: "contentType"},
		{name: "zero size", input: services.CreateMediaInput{OrgID: "org-1", UserID: "user-1", Name: "x", ContentType: "text/html", Tags: []string{"html"}}, field: "size"},
		{name: "too large", input: services.CreateMediaInput{OrgID: "org-1", UserID: "user-1", Name: "x", ContentType: "text/html", Size: 1<<30 + 1, Tags: []string{"html"}}, field: "size"},
		{name: "no tags", input: services.CreateMediaInput{OrgID: "org-1", UserID: "user-1", Name: "x", ContentType: "text/html", Size: 1}, field: "tags"},
		{name: "empty tag", input: services.CreateMediaInput{OrgID: "org-1", UserID: "user-1", Name: "x", ContentType: "text/html", Size: 1, Tags: []string{" "}}, field: "tags"},
		{name: "past expiry", input: services.CreateMediaInput{OrgID: "org-1", UserID: "user-1", Name: "x", ContentType: "text/html", Size: 1, Tags: []string{"html"}, ExpiresAt: &past}, field: "expiresAt"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.Create(context.Background(), tt.input)
			var validationErr *validation.Error
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected validation error, got %v", err)
			}
			if validationErr.Field != tt.field {
				t.Fatalf("expected field %q, got %q", tt.field, validationErr.Field)
			}
		})
	}
}

func TestStartUploadPendingAndReplacement(t *testing.T) {
	store := &fakeMediaStore{
		found: true,
		media: entities.Media{
			ID:              "media-1",
			OrgID:           "org-1",
			ObjectKey:       "media/org-1/key",
			ContentType:     "video/mp4",
			Size:            100,
			Status:          entities.MediaStatusPending,
			UploadStartedAt: time.Now().UTC().Add(-time.Hour),
		},
	}
	objects := &fakeObjects{presignURL: "https://storage.example.com/upload"}
	service := newMediaService(store, objects, &fakePurger{})

	result, err := service.StartUpload(context.Background(), services.UploadMediaInput{
		OrgID:       "org-1",
		ID:          "media-1",
		ContentType: "text/html",
		Size:        200,
	})
	if err != nil {
		t.Fatalf("start pending upload: %v", err)
	}
	if got, want := *store.update.Size, int64(200); got != want {
		t.Fatalf("expected size %d, got %d", want, got)
	}
	if got, want := *store.update.ContentType, "text/html"; got != want {
		t.Fatalf("expected content type %q, got %q", want, got)
	}
	if store.update.PendingSize != nil {
		t.Fatal("expected no pending size for initial upload")
	}

	store.media.Status = entities.MediaStatusReady
	store.media.Size = 200
	store.media.ContentType = "text/html"
	store.media.PendingSize = nil
	result, err = service.StartUpload(context.Background(), services.UploadMediaInput{
		OrgID:       "org-1",
		ID:          "media-1",
		ContentType: "image/png",
		Size:        300,
	})
	if err != nil {
		t.Fatalf("start replacement upload: %v", err)
	}
	if got, want := *store.update.PendingSize, int64(300); got != want {
		t.Fatalf("expected pending size %d, got %d", want, got)
	}
	if store.update.Size != nil || store.update.ContentType != nil {
		t.Fatal("replacement must not change current size or content type")
	}
	if got, want := result.Media.Status, entities.MediaStatusReady; got != want {
		t.Fatalf("expected ready status during replacement, got %q", got)
	}
}

func TestCompleteInitialUpload(t *testing.T) {
	start := time.Now().UTC().Add(-time.Minute)
	store := &fakeMediaStore{
		found: true,
		media: entities.Media{
			ID:              "media-1",
			OrgID:           "org-1",
			ObjectKey:       "media/org-1/key",
			ContentType:     "video/mp4",
			Size:            100,
			Status:          entities.MediaStatusPending,
			UploadStartedAt: start,
		},
	}
	objects := &fakeObjects{
		headSize:         100,
		headType:         "video/mp4",
		headLastModified: time.Now().UTC(),
		headFound:        true,
	}
	purger := &fakePurger{}
	service := newMediaService(store, objects, purger)

	media, err := service.Complete(context.Background(), "org-1", "media-1")
	if err != nil {
		t.Fatalf("complete media: %v", err)
	}
	if got, want := media.Status, entities.MediaStatusReady; got != want {
		t.Fatalf("expected status %q, got %q", want, got)
	}
	if len(purger.calls) != 0 {
		t.Fatalf("expected no purge for initial upload, got %v", purger.calls)
	}
	if !store.update.ClearPending {
		t.Fatal("expected pending size to be cleared")
	}
}

func TestCompleteReplacementPurges(t *testing.T) {
	start := time.Now().UTC().Add(-time.Minute)
	pendingSize := int64(200)
	store := &fakeMediaStore{
		found: true,
		media: entities.Media{
			ID:              "media-1",
			OrgID:           "org-1",
			ObjectKey:       "media/org-1/key",
			ContentType:     "video/mp4",
			Size:            100,
			Status:          entities.MediaStatusReady,
			PendingSize:     &pendingSize,
			UploadStartedAt: start,
		},
	}
	objects := &fakeObjects{
		headSize:         200,
		headType:         "text/html",
		headLastModified: time.Now().UTC(),
		headFound:        true,
	}
	purger := &fakePurger{}
	service := newMediaService(store, objects, purger)

	media, err := service.Complete(context.Background(), "org-1", "media-1")
	if err != nil {
		t.Fatalf("complete replacement: %v", err)
	}
	if got, want := media.ContentType, "text/html"; got != want {
		t.Fatalf("expected content type %q, got %q", want, got)
	}
	if got, want := purger.calls, []string{"https://media.example.com/media/org-1/key"}; len(got) != 1 || got[0] != want[0] {
		t.Fatalf("expected purge %v, got %v", want, got)
	}
}

func TestCompleteIdempotent(t *testing.T) {
	store := &fakeMediaStore{
		found: true,
		media: entities.Media{ID: "media-1", OrgID: "org-1", Status: entities.MediaStatusReady, Tags: []string{"mp4"}},
	}
	objects := &fakeObjects{}
	service := newMediaService(store, objects, &fakePurger{})

	if _, err := service.Complete(context.Background(), "org-1", "media-1"); err != nil {
		t.Fatalf("complete ready media: %v", err)
	}
	if objects.headCalls != 0 {
		t.Fatalf("expected no HEAD for idempotent complete, got %d", objects.headCalls)
	}
}

func TestCompleteIncompleteAndMismatch(t *testing.T) {
	start := time.Now().UTC().Add(-time.Minute)

	t.Run("missing object", func(t *testing.T) {
		store := &fakeMediaStore{found: true, media: entities.Media{ID: "media-1", OrgID: "org-1", Size: 10, Status: entities.MediaStatusPending, UploadStartedAt: start}}
		service := newMediaService(store, &fakeObjects{headFound: false}, &fakePurger{})
		_, err := service.Complete(context.Background(), "org-1", "media-1")
		if !errors.Is(err, entities.ErrMediaUploadIncomplete) {
			t.Fatalf("expected incomplete upload, got %v", err)
		}
	})

	t.Run("stale object", func(t *testing.T) {
		store := &fakeMediaStore{found: true, media: entities.Media{ID: "media-1", OrgID: "org-1", Size: 10, Status: entities.MediaStatusPending, UploadStartedAt: start}}
		objects := &fakeObjects{headFound: true, headSize: 10, headLastModified: start.Add(-time.Hour)}
		service := newMediaService(store, objects, &fakePurger{})
		_, err := service.Complete(context.Background(), "org-1", "media-1")
		if !errors.Is(err, entities.ErrMediaUploadIncomplete) {
			t.Fatalf("expected stale upload, got %v", err)
		}
	})

	t.Run("wrong size initial upload discards all versions", func(t *testing.T) {
		store := &fakeMediaStore{found: true, media: entities.Media{ID: "media-1", OrgID: "org-1", Size: 10, Status: entities.MediaStatusPending, UploadStartedAt: start}}
		objects := &fakeObjects{headFound: true, headSize: 99, headLastModified: time.Now().UTC()}
		service := newMediaService(store, objects, &fakePurger{})
		_, err := service.Complete(context.Background(), "org-1", "media-1")
		var validationErr *validation.Error
		if !errors.As(err, &validationErr) {
			t.Fatalf("expected validation error, got %v", err)
		}
		if objects.deleteAllCalls != 1 {
			t.Fatalf("expected all versions to be discarded, got %d", objects.deleteAllCalls)
		}
	})

	t.Run("wrong size replacement restores previous version", func(t *testing.T) {
		pendingSize := int64(20)
		store := &fakeMediaStore{found: true, media: entities.Media{ID: "media-1", OrgID: "org-1", Size: 10, Status: entities.MediaStatusReady, PendingSize: &pendingSize, UploadStartedAt: start}}
		objects := &fakeObjects{headFound: true, headSize: 99, headLastModified: time.Now().UTC()}
		service := newMediaService(store, objects, &fakePurger{})
		_, err := service.Complete(context.Background(), "org-1", "media-1")
		var validationErr *validation.Error
		if !errors.As(err, &validationErr) {
			t.Fatalf("expected validation error, got %v", err)
		}
		if objects.deleteCurrent != 1 || objects.deleteAllCalls != 0 {
			t.Fatalf("expected current version to be discarded, got current=%d all=%d", objects.deleteCurrent, objects.deleteAllCalls)
		}
	})

	t.Run("purge failure keeps replacement pending", func(t *testing.T) {
		pendingSize := int64(20)
		store := &fakeMediaStore{found: true, media: entities.Media{ID: "media-1", OrgID: "org-1", ObjectKey: "key", Size: 10, Status: entities.MediaStatusReady, PendingSize: &pendingSize, UploadStartedAt: start}}
		objects := &fakeObjects{headFound: true, headSize: 20, headType: "text/html", headLastModified: time.Now().UTC()}
		service := newMediaService(store, objects, &fakePurger{err: errors.New("cdn down")})
		_, err := service.Complete(context.Background(), "org-1", "media-1")
		if !errors.Is(err, entities.ErrMediaStorage) {
			t.Fatalf("expected storage error, got %v", err)
		}
		if store.updateCalls != 0 {
			t.Fatal("expected no metadata commit when purge fails")
		}
	})
}

func TestUpdateAndClearExpiry(t *testing.T) {
	future := time.Now().UTC().Add(time.Hour)
	store := &fakeMediaStore{found: true, media: entities.Media{ID: "media-1", OrgID: "org-1", Name: "Old", Tags: []string{"mp4"}}}
	service := newMediaService(store, &fakeObjects{}, &fakePurger{})

	name := " New "
	tags := []string{" HTML ", "Page"}
	media, err := service.Update(context.Background(), services.UpdateMediaInput{
		OrgID: "org-1",
		ID:    "media-1",
		Name:  &name,
		Tags:  &tags,
	})
	if err != nil {
		t.Fatalf("update media: %v", err)
	}
	if got, want := media.Name, "New"; got != want {
		t.Fatalf("expected name %q, got %q", want, got)
	}
	if got, want := media.Tags, []string{"html", "page"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("expected tags %v, got %v", want, got)
	}

	if _, err := service.Update(context.Background(), services.UpdateMediaInput{OrgID: "org-1", ID: "media-1", ExpiresAt: &future}); err != nil {
		t.Fatalf("set expiry: %v", err)
	}
	if store.update.ExpiresAt == nil {
		t.Fatal("expected expiry update")
	}
	if _, err := service.Update(context.Background(), services.UpdateMediaInput{OrgID: "org-1", ID: "media-1", ClearExpiry: true}); err != nil {
		t.Fatalf("clear expiry: %v", err)
	}
	if !store.update.ClearExpiry {
		t.Fatal("expected clear expiry update")
	}
}

func TestUpdateDispositionCopiesObjectMetadata(t *testing.T) {
	store := &fakeMediaStore{
		found: true,
		media: entities.Media{
			ID:          "media-1",
			OrgID:       "org-1",
			Name:        "report.pdf",
			ObjectKey:   "media/org-1/key",
			ContentType: "application/pdf",
			Status:      entities.MediaStatusReady,
			Disposition: entities.MediaDispositionInline,
		},
	}
	objects := &fakeObjects{}
	purger := &fakePurger{}
	service := newMediaService(store, objects, purger)

	disposition := entities.MediaDispositionAttachment
	updated, err := service.Update(context.Background(), services.UpdateMediaInput{
		OrgID:       "org-1",
		ID:          "media-1",
		Disposition: &disposition,
	})
	if err != nil {
		t.Fatalf("update disposition: %v", err)
	}
	if got, want := updated.Disposition, disposition; got != want {
		t.Fatalf("expected disposition %q, got %q", want, got)
	}
	if objects.copyCalls != 1 {
		t.Fatalf("expected one metadata copy, got %d", objects.copyCalls)
	}
	wantHeader := `attachment; filename="report.pdf"; filename*=UTF-8''report.pdf`
	if got := objects.copyDisposition; got != wantHeader {
		t.Fatalf("expected Content-Disposition %q, got %q", wantHeader, got)
	}
	if got, want := purger.calls, []string{"https://media.example.com/media/org-1/key"}; len(got) != 1 || got[0] != want[0] {
		t.Fatalf("expected purge %v, got %v", want, got)
	}

	// Renaming an attachment updates the filename in the object header.
	name := "renamed.pdf"
	updated, err = service.Update(context.Background(), services.UpdateMediaInput{
		OrgID: "org-1",
		ID:    "media-1",
		Name:  &name,
	})
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if got, want := updated.Name, name; got != want {
		t.Fatalf("expected name %q, got %q", want, got)
	}
	if objects.copyCalls != 2 {
		t.Fatalf("expected rename to copy metadata, got %d copies", objects.copyCalls)
	}
	wantHeader = `attachment; filename="renamed.pdf"; filename*=UTF-8''renamed.pdf`
	if got := objects.copyDisposition; got != wantHeader {
		t.Fatalf("expected Content-Disposition %q, got %q", wantHeader, got)
	}

	// Tag-only updates do not rewrite object metadata.
	tags := []string{"pdf", "renamed"}
	if _, err := service.Update(context.Background(), services.UpdateMediaInput{
		OrgID: "org-1",
		ID:    "media-1",
		Tags:  &tags,
	}); err != nil {
		t.Fatalf("update tags: %v", err)
	}
	if objects.copyCalls != 2 {
		t.Fatalf("expected no metadata copy for tags, got %d", objects.copyCalls)
	}
}

func TestUpdateDispositionStorageFailure(t *testing.T) {
	store := &fakeMediaStore{
		found: true,
		media: entities.Media{
			ID:          "media-1",
			OrgID:       "org-1",
			Name:        "report.pdf",
			ObjectKey:   "media/org-1/key",
			ContentType: "application/pdf",
			Status:      entities.MediaStatusReady,
			Disposition: entities.MediaDispositionInline,
		},
	}
	objects := &fakeObjects{copyErr: errors.New("b2 down")}
	service := newMediaService(store, objects, &fakePurger{})

	disposition := entities.MediaDispositionAttachment
	_, err := service.Update(context.Background(), services.UpdateMediaInput{
		OrgID:       "org-1",
		ID:          "media-1",
		Disposition: &disposition,
	})
	if !errors.Is(err, entities.ErrMediaStorage) {
		t.Fatalf("expected storage error, got %v", err)
	}
	if store.updateCalls != 0 {
		t.Fatal("expected no metadata commit when object metadata update fails")
	}
}

func TestDeleteAndList(t *testing.T) {
	store := &fakeMediaStore{found: true, media: entities.Media{ID: "media-1", OrgID: "org-1", ObjectKey: "media/org-1/key", Status: entities.MediaStatusReady}}
	objects := &fakeObjects{}
	purger := &fakePurger{}
	service := newMediaService(store, objects, purger)

	if err := service.Delete(context.Background(), "org-1", "media-1"); err != nil {
		t.Fatalf("delete media: %v", err)
	}
	if store.deletingID != "media-1" || store.deletedID != "media-1" {
		t.Fatalf("expected media to be marked deleting and removed, got deleting=%q deleted=%q", store.deletingID, store.deletedID)
	}
	if objects.deleteAllCalls != 1 || len(purger.calls) != 1 {
		t.Fatalf("expected object deletion and purge, got object=%d purge=%d", objects.deleteAllCalls, len(purger.calls))
	}

	store.listItems = []entities.Media{
		{ID: "media-1"}, {ID: "media-2"}, {ID: "media-3"},
	}
	result, err := service.List(context.Background(), services.ListMediaInput{OrgID: "org-1", Tags: []string{" MP4 ", "video", "mp4"}, Limit: 2})
	if err != nil {
		t.Fatalf("list media: %v", err)
	}
	if got, want := len(result.Items), 2; got != want {
		t.Fatalf("expected %d items, got %d", want, got)
	}
	if result.NextOffset == nil || *result.NextOffset != 2 {
		t.Fatalf("expected next offset 2, got %v", result.NextOffset)
	}
	if got, want := store.filter.Tags, []string{"mp4", "video"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("expected tags %v, got %v", want, got)
	}
	if got, want := store.filter.Limit, 3; got != want {
		t.Fatalf("expected store limit %d, got %d", want, got)
	}
}

func TestPublicURL(t *testing.T) {
	service := newMediaService(&fakeMediaStore{}, &fakeObjects{}, &fakePurger{})
	ready := entities.Media{ObjectKey: "media/org-1/key", Status: entities.MediaStatusReady}
	pending := entities.Media{ObjectKey: "media/org-1/key", Status: entities.MediaStatusPending}
	if got, want := service.PublicURL(ready), "https://media.example.com/media/org-1/key"; got != want {
		t.Fatalf("expected URL %q, got %q", want, got)
	}
	if got := service.PublicURL(pending); got != "" {
		t.Fatalf("expected empty URL for pending media, got %q", got)
	}
}
