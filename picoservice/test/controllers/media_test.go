package controllerstest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"picoservice/internal/controllers"
	"picoservice/internal/entities"
	"picoservice/internal/httpx"
	"picoservice/internal/services"
	"picoservice/internal/validation"
	"picoservice/test/fakes"
)

func TestMediaCreateReturnsUploadTarget(t *testing.T) {
	service := &fakes.MediaService{
		CreateFunc: func(_ context.Context, in services.CreateMediaInput) (services.MediaUploadResult, error) {
			if in.OrgID != "org-1" || in.UserID != "user-1" {
				t.Fatalf("unexpected identity: %q %q", in.OrgID, in.UserID)
			}
			if got, want := in.Tags, []string{"mp4", "video"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
				t.Fatalf("expected tags %v, got %v", want, got)
			}
			if got, want := in.Disposition, entities.MediaDispositionAttachment; got != want {
				t.Fatalf("expected disposition %q, got %q", want, got)
			}
			return services.MediaUploadResult{
				Media: entities.Media{
					ID:          "media-1",
					OrgID:       in.OrgID,
					UserID:      in.UserID,
					Name:        in.Name,
					ContentType: in.ContentType,
					Size:        in.Size,
					Status:      entities.MediaStatusPending,
					Disposition: in.Disposition,
					Tags:        in.Tags,
				},
				Upload: services.MediaUploadTarget{
					URL:       "https://storage.example.com/upload",
					Headers:   map[string]string{"Content-Type": "video/mp4"},
					ExpiresAt: time.Now().UTC().Add(time.Minute),
				},
			}, nil
		},
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/orgs/org-1/media?orgId=org-1", strings.NewReader(`{"name":"Launch","contentType":"video/mp4","size":1024,"tags":["mp4","video"],"disposition":"attachment"}`))
	req = withIdentity(req, "org-1", "user-1")

	controllers.NewMediaController(testLogger(), service).Create(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, rec.Code, rec.Body.String())
	}
	if got, want := rec.Header().Get(httpx.HeaderLocation), "/orgs/org-1/media/media-1"; got != want {
		t.Fatalf("expected Location %q, got %q", want, got)
	}
	var body struct {
		Media  map[string]any `json:"media"`
		Upload struct {
			URL    string            `json:"url"`
			Method string            `json:"method"`
			Header map[string]string `json:"headers"`
		} `json:"upload"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got, want := body.Upload.URL, "https://storage.example.com/upload"; got != want {
		t.Fatalf("expected upload URL %q, got %q", want, got)
	}
	if got, want := body.Upload.Method, http.MethodPut; got != want {
		t.Fatalf("expected method %q, got %q", want, got)
	}
	if got, want := body.Media["status"], "pending"; got != want {
		t.Fatalf("expected status %q, got %v", want, got)
	}
	if got, want := body.Media["disposition"], "attachment"; got != want {
		t.Fatalf("expected disposition %q, got %v", want, got)
	}
}

func TestMediaCompleteAndStorageError(t *testing.T) {
	service := &fakes.MediaService{
		CompleteFunc: func(_ context.Context, orgID, id string) (entities.Media, error) {
			return entities.Media{
				ID:          id,
				OrgID:       orgID,
				Status:      entities.MediaStatusReady,
				ContentType: "video/mp4",
				Tags:        []string{"mp4"},
			}, nil
		},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/orgs/org-1/media/media-1/complete?orgId=org-1", nil)
	req = withIdentity(req, "org-1", "user-1")
	req = withRouteParams(req, map[string]string{"mediaID": "media-1"})

	controllers.NewMediaController(testLogger(), service).Complete(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	service.CompleteFunc = func(context.Context, string, string) (entities.Media, error) {
		return entities.Media{}, entities.ErrMediaStorage
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/orgs/org-1/media/media-1/complete?orgId=org-1", nil)
	req = withIdentity(req, "org-1", "user-1")
	req = withRouteParams(req, map[string]string{"mediaID": "media-1"})

	controllers.NewMediaController(testLogger(), service).Complete(rec, req)
	assertJSONError(t, rec, http.StatusBadGateway, "media storage unavailable")
}

func TestMediaUpdateExpiryAndTags(t *testing.T) {
	service := &fakes.MediaService{
		UpdateFunc: func(_ context.Context, in services.UpdateMediaInput) (entities.Media, error) {
			if in.Name == nil || *in.Name != "Renamed" {
				t.Fatalf("expected name update, got %v", in.Name)
			}
			if in.Tags == nil || len(*in.Tags) != 1 || (*in.Tags)[0] != "mp4" {
				t.Fatalf("expected tags [mp4], got %v", in.Tags)
			}
			if !in.ClearExpiry {
				t.Fatal("expected expiry to be cleared")
			}
			if in.Disposition == nil || *in.Disposition != entities.MediaDispositionInline {
				t.Fatalf("expected disposition inline, got %v", in.Disposition)
			}
			return entities.Media{ID: in.ID, OrgID: in.OrgID, Name: *in.Name, Status: entities.MediaStatusReady, Disposition: *in.Disposition, Tags: *in.Tags}, nil
		},
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/orgs/org-1/media/media-1?orgId=org-1", strings.NewReader(`{"name":"Renamed","tags":["mp4"],"disposition":"inline","expiresAt":null}`))
	req = withIdentity(req, "org-1", "user-1")
	req = withRouteParams(req, map[string]string{"mediaID": "media-1"})

	controllers.NewMediaController(testLogger(), service).Update(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
}

func TestMediaUpdateRejectsMalformedExpiry(t *testing.T) {
	service := &fakes.MediaService{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/orgs/org-1/media/media-1?orgId=org-1", strings.NewReader(`{"expiresAt":"tomorrow"}`))
	req = withIdentity(req, "org-1", "user-1")
	req = withRouteParams(req, map[string]string{"mediaID": "media-1"})

	controllers.NewMediaController(testLogger(), service).Update(rec, req)
	assertJSONError(t, rec, http.StatusBadRequest, "expiresAt must be an RFC 3339 timestamp or null")
}

func TestMediaListTagsAndDelete(t *testing.T) {
	service := &fakes.MediaService{
		ListFunc: func(_ context.Context, in services.ListMediaInput) (services.MediaList, error) {
			if got, want := in.Tags, []string{"mp4", "video"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
				t.Fatalf("expected tags %v, got %v", want, got)
			}
			return services.MediaList{Items: []entities.Media{{ID: "media-1", Status: entities.MediaStatusReady, Tags: []string{"mp4"}}}}, nil
		},
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/orgs/org-1/media?orgId=org-1&tags=mp4,video", nil)
	req = withIdentity(req, "org-1", "user-1")

	controllers.NewMediaController(testLogger(), service).List(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	service.DeleteFunc = func(context.Context, string, string) error {
		return entities.ErrMediaNotFound
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/orgs/org-1/media/media-1?orgId=org-1", nil)
	req = withIdentity(req, "org-1", "user-1")
	req = withRouteParams(req, map[string]string{"mediaID": "media-1"})

	controllers.NewMediaController(testLogger(), service).Delete(rec, req)
	assertJSONError(t, rec, http.StatusNotFound, "media not found")

	service.DeleteFunc = func(context.Context, string, string) error {
		return entities.ErrMediaStorage
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/orgs/org-1/media/media-1?orgId=org-1", nil)
	req = withIdentity(req, "org-1", "user-1")
	req = withRouteParams(req, map[string]string{"mediaID": "media-1"})

	controllers.NewMediaController(testLogger(), service).Delete(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected deferred delete status %d, got %d", http.StatusNoContent, rec.Code)
	}

	service.DeleteFunc = func(context.Context, string, string) error {
		return errors.New("database unavailable")
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/orgs/org-1/media/media-1?orgId=org-1", nil)
	req = withIdentity(req, "org-1", "user-1")
	req = withRouteParams(req, map[string]string{"mediaID": "media-1"})

	controllers.NewMediaController(testLogger(), service).Delete(rec, req)
	assertJSONError(t, rec, http.StatusInternalServerError, "internal server error")
}

func TestMediaCreateValidation(t *testing.T) {
	service := &fakes.MediaService{
		CreateFunc: func(context.Context, services.CreateMediaInput) (services.MediaUploadResult, error) {
			return services.MediaUploadResult{}, &validation.Error{Field: "tags", Message: "tags must contain at least one item, including the file extension"}
		},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/orgs/org-1/media?orgId=org-1", strings.NewReader(`{"name":"x","contentType":"text/html","size":1}`))
	req = withIdentity(req, "org-1", "user-1")

	controllers.NewMediaController(testLogger(), service).Create(rec, req)
	assertJSONError(t, rec, http.StatusBadRequest, "tags must contain at least one item, including the file extension")
}
