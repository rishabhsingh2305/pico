package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"picoservice/internal/entities"
	"picoservice/internal/httpx"
	"picoservice/internal/services"
	"picoservice/internal/validation"
)

// MediaService is the media behavior used by the HTTP controllers.
type MediaService interface {
	Create(ctx context.Context, in services.CreateMediaInput) (services.MediaUploadResult, error)
	StartUpload(ctx context.Context, in services.UploadMediaInput) (services.MediaUploadResult, error)
	Complete(ctx context.Context, orgID, id string) (entities.Media, error)
	Get(ctx context.Context, orgID, id string) (entities.Media, error)
	List(ctx context.Context, in services.ListMediaInput) (services.MediaList, error)
	Update(ctx context.Context, in services.UpdateMediaInput) (entities.Media, error)
	Delete(ctx context.Context, orgID, id string) error
	PublicURL(media entities.Media) string
}

// MediaController serves media management endpoints.
type MediaController struct {
	logger  *slog.Logger
	service MediaService
}

// NewMediaController returns a media controller backed by service.
func NewMediaController(logger *slog.Logger, service MediaService) *MediaController {
	if logger == nil {
		logger = slog.Default()
	}
	return &MediaController{logger: logger, service: service}
}

// Create handles POST /orgs/{orgID}/media.
func (c *MediaController) Create(w http.ResponseWriter, r *http.Request) {
	id, ok := requestIdentity(w, r)
	if !ok {
		return
	}

	var request createMediaRequest
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid request body")
		return
	}

	result, err := c.service.Create(r.Context(), services.CreateMediaInput{
		OrgID:       id.OrgID,
		UserID:      id.UserID,
		Name:        request.Name,
		ContentType: request.ContentType,
		Size:        request.Size,
		Tags:        request.Tags,
		Disposition: entities.MediaDisposition(request.Disposition),
		ExpiresAt:   request.ExpiresAt,
	})
	if err != nil {
		c.writeError(w, r, err)
		return
	}

	w.Header().Set(httpx.HeaderLocation, "/orgs/"+result.Media.OrgID+"/media/"+result.Media.ID)
	httpx.WriteJSON(w, r, http.StatusCreated, c.uploadResponse(result))
}

// StartUpload handles POST /orgs/{orgID}/media/{mediaID}/upload.
func (c *MediaController) StartUpload(w http.ResponseWriter, r *http.Request) {
	id, ok := requestIdentity(w, r)
	if !ok {
		return
	}

	var request uploadMediaRequest
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid request body")
		return
	}

	result, err := c.service.StartUpload(r.Context(), services.UploadMediaInput{
		OrgID:       id.OrgID,
		ID:          chi.URLParam(r, "mediaID"),
		ContentType: request.ContentType,
		Size:        request.Size,
	})
	if err != nil {
		c.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, c.uploadResponse(result))
}

// Complete handles POST /orgs/{orgID}/media/{mediaID}/complete.
func (c *MediaController) Complete(w http.ResponseWriter, r *http.Request) {
	id, ok := requestIdentity(w, r)
	if !ok {
		return
	}

	media, err := c.service.Complete(r.Context(), id.OrgID, chi.URLParam(r, "mediaID"))
	if err != nil {
		c.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, c.mediaResponse(media))
}

// List handles GET and HEAD /orgs/{orgID}/media.
func (c *MediaController) List(w http.ResponseWriter, r *http.Request) {
	id, ok := requestIdentity(w, r)
	if !ok {
		return
	}

	limit, offset, message := parsePagination(r)
	if message != "" {
		httpx.WriteError(w, r, http.StatusBadRequest, message)
		return
	}

	result, err := c.service.List(r.Context(), services.ListMediaInput{
		OrgID:  id.OrgID,
		Tags:   parseTags(r.URL.Query()),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		c.writeError(w, r, err)
		return
	}

	response := mediaListResponse{
		Items:      make([]mediaResponse, 0, len(result.Items)),
		NextOffset: result.NextOffset,
	}
	for _, media := range result.Items {
		response.Items = append(response.Items, c.mediaResponse(media))
	}
	httpx.WriteJSON(w, r, http.StatusOK, response)
}

// Get handles GET and HEAD /orgs/{orgID}/media/{mediaID}.
func (c *MediaController) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := requestIdentity(w, r)
	if !ok {
		return
	}

	media, err := c.service.Get(r.Context(), id.OrgID, chi.URLParam(r, "mediaID"))
	if err != nil {
		c.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, c.mediaResponse(media))
}

// Update handles PATCH /orgs/{orgID}/media/{mediaID}.
func (c *MediaController) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := requestIdentity(w, r)
	if !ok {
		return
	}

	var request updateMediaRequest
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid request body")
		return
	}

	expiresAt, clearExpiry, _, err := parseOptionalExpiry(request.ExpiresAt)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	var disposition *entities.MediaDisposition
	if request.Disposition != nil {
		value := entities.MediaDisposition(*request.Disposition)
		disposition = &value
	}

	media, err := c.service.Update(r.Context(), services.UpdateMediaInput{
		OrgID:       id.OrgID,
		ID:          chi.URLParam(r, "mediaID"),
		Name:        request.Name,
		Tags:        request.Tags,
		Disposition: disposition,
		ExpiresAt:   expiresAt,
		ClearExpiry: clearExpiry,
	})
	if err != nil {
		c.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, c.mediaResponse(media))
}

// Delete handles DELETE /orgs/{orgID}/media/{mediaID}.
func (c *MediaController) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := requestIdentity(w, r)
	if !ok {
		return
	}

	err := c.service.Delete(r.Context(), id.OrgID, chi.URLParam(r, "mediaID"))
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, entities.ErrMediaNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, "media not found")
	case errors.Is(err, entities.ErrMediaStorage):
		// The record is already hidden. Cleanup is retried by the job.
		c.logger.WarnContext(r.Context(), "media deletion deferred",
			"media_id", chi.URLParam(r, "mediaID"),
			"error", err,
			"request_id", httpx.RequestID(r.Context()),
		)
		w.WriteHeader(http.StatusNoContent)
	default:
		logInternalError(c.logger, w, r, "media delete failed", err)
	}
}

func (c *MediaController) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var validationErr *validation.Error
	switch {
	case errors.As(err, &validationErr):
		httpx.WriteError(w, r, http.StatusBadRequest, validationErr.Message)
	case errors.Is(err, entities.ErrMediaNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, "media not found")
	case errors.Is(err, entities.ErrMediaUploadIncomplete):
		httpx.WriteError(w, r, http.StatusConflict, "upload not complete")
	case errors.Is(err, entities.ErrMediaStorage):
		c.logger.Error("media storage failed",
			"error", err,
			"method", r.Method,
			"path", r.URL.Path,
			"request_id", httpx.RequestID(r.Context()),
		)
		httpx.WriteError(w, r, http.StatusBadGateway, "media storage unavailable")
	default:
		logInternalError(c.logger, w, r, "media request failed", err)
	}
}

type createMediaRequest struct {
	Name        string     `json:"name"`
	ContentType string     `json:"contentType"`
	Size        int64      `json:"size"`
	Tags        []string   `json:"tags"`
	Disposition string     `json:"disposition"`
	ExpiresAt   *time.Time `json:"expiresAt"`
}

type uploadMediaRequest struct {
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
}

type updateMediaRequest struct {
	Name        *string         `json:"name"`
	Tags        *[]string       `json:"tags"`
	Disposition *string         `json:"disposition"`
	ExpiresAt   json.RawMessage `json:"expiresAt"`
}

type mediaResponse struct {
	ID          string     `json:"id"`
	OrgID       string     `json:"orgId"`
	UserID      string     `json:"userId"`
	Name        string     `json:"name"`
	ContentType string     `json:"contentType"`
	Size        int64      `json:"size"`
	Status      string     `json:"status"`
	Disposition string     `json:"disposition"`
	ExpiresAt   *time.Time `json:"expiresAt"`
	Permanent   bool       `json:"permanent"`
	Tags        []string   `json:"tags"`
	URL         string     `json:"url"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

type uploadResponse struct {
	URL       string            `json:"url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expiresAt"`
}

type mediaUploadResponse struct {
	Media  mediaResponse  `json:"media"`
	Upload uploadResponse `json:"upload"`
}

type mediaListResponse struct {
	Items      []mediaResponse `json:"items"`
	NextOffset *int            `json:"nextOffset"`
}

func (c *MediaController) mediaResponse(media entities.Media) mediaResponse {
	tags := media.Tags
	if tags == nil {
		tags = []string{}
	}
	disposition := media.Disposition
	if disposition == "" {
		disposition = entities.MediaDispositionAuto
	}
	return mediaResponse{
		ID:          media.ID,
		OrgID:       media.OrgID,
		UserID:      media.UserID,
		Name:        media.Name,
		ContentType: media.ContentType,
		Size:        media.Size,
		Status:      string(media.Status),
		Disposition: string(disposition),
		ExpiresAt:   media.ExpiresAt,
		Permanent:   media.Permanent(),
		Tags:        tags,
		URL:         c.service.PublicURL(media),
		CreatedAt:   media.CreatedAt,
		UpdatedAt:   media.UpdatedAt,
	}
}

func (c *MediaController) uploadResponse(result services.MediaUploadResult) mediaUploadResponse {
	headers := result.Upload.Headers
	if headers == nil {
		headers = map[string]string{}
	}
	return mediaUploadResponse{
		Media: c.mediaResponse(result.Media),
		Upload: uploadResponse{
			URL:       result.Upload.URL,
			Method:    http.MethodPut,
			Headers:   headers,
			ExpiresAt: result.Upload.ExpiresAt,
		},
	}
}

func parseOptionalExpiry(raw json.RawMessage) (*time.Time, bool, bool, error) {
	if len(raw) == 0 {
		return nil, false, false, nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, true, true, nil
	}

	var expiry time.Time
	if err := json.Unmarshal(raw, &expiry); err != nil {
		return nil, false, true, errors.New("expiresAt must be an RFC 3339 timestamp or null")
	}
	return &expiry, false, true, nil
}
