package fakes

import (
	"context"
	"time"

	"picoservice/internal/entities"
	"picoservice/internal/services"
)

// MediaService is a configurable fake media service.
type MediaService struct {
	CreateFunc      func(context.Context, services.CreateMediaInput) (services.MediaUploadResult, error)
	StartUploadFunc func(context.Context, services.UploadMediaInput) (services.MediaUploadResult, error)
	CompleteFunc    func(context.Context, string, string) (entities.Media, error)
	GetFunc         func(context.Context, string, string) (entities.Media, error)
	ListFunc        func(context.Context, services.ListMediaInput) (services.MediaList, error)
	UpdateFunc      func(context.Context, services.UpdateMediaInput) (entities.Media, error)
	DeleteFunc      func(context.Context, string, string) error
	PublicURLFunc   func(entities.Media) string
}

func (s *MediaService) Create(ctx context.Context, in services.CreateMediaInput) (services.MediaUploadResult, error) {
	if s.CreateFunc != nil {
		return s.CreateFunc(ctx, in)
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
			Tags:        in.Tags,
			CreatedAt:   time.Now().UTC(),
			UpdatedAt:   time.Now().UTC(),
		},
		Upload: services.MediaUploadTarget{
			URL:       "https://example.com/upload",
			Headers:   map[string]string{"Content-Type": in.ContentType},
			ExpiresAt: time.Now().UTC().Add(time.Minute),
		},
	}, nil
}

func (s *MediaService) StartUpload(ctx context.Context, in services.UploadMediaInput) (services.MediaUploadResult, error) {
	if s.StartUploadFunc != nil {
		return s.StartUploadFunc(ctx, in)
	}
	return services.MediaUploadResult{
		Media: entities.Media{
			ID:          in.ID,
			OrgID:       in.OrgID,
			ContentType: in.ContentType,
			Size:        in.Size,
			Status:      entities.MediaStatusPending,
			Tags:        []string{"bin"},
		},
		Upload: services.MediaUploadTarget{
			URL:       "https://example.com/upload",
			Headers:   map[string]string{"Content-Type": in.ContentType},
			ExpiresAt: time.Now().UTC().Add(time.Minute),
		},
	}, nil
}

func (s *MediaService) Complete(ctx context.Context, orgID, id string) (entities.Media, error) {
	if s.CompleteFunc != nil {
		return s.CompleteFunc(ctx, orgID, id)
	}
	return entities.Media{
		ID:          id,
		OrgID:       orgID,
		Name:        "Media",
		ContentType: "application/octet-stream",
		Status:      entities.MediaStatusReady,
		Tags:        []string{"bin"},
	}, nil
}

func (s *MediaService) Get(ctx context.Context, orgID, id string) (entities.Media, error) {
	if s.GetFunc != nil {
		return s.GetFunc(ctx, orgID, id)
	}
	return entities.Media{
		ID:          id,
		OrgID:       orgID,
		Name:        "Media",
		ContentType: "application/octet-stream",
		Status:      entities.MediaStatusReady,
		Tags:        []string{"bin"},
	}, nil
}

func (s *MediaService) List(ctx context.Context, in services.ListMediaInput) (services.MediaList, error) {
	if s.ListFunc != nil {
		return s.ListFunc(ctx, in)
	}
	return services.MediaList{Items: []entities.Media{}}, nil
}

func (s *MediaService) Update(ctx context.Context, in services.UpdateMediaInput) (entities.Media, error) {
	if s.UpdateFunc != nil {
		return s.UpdateFunc(ctx, in)
	}
	return entities.Media{
		ID:     in.ID,
		OrgID:  in.OrgID,
		Name:   "Media",
		Status: entities.MediaStatusReady,
		Tags:   []string{"bin"},
	}, nil
}

func (s *MediaService) Delete(ctx context.Context, orgID, id string) error {
	if s.DeleteFunc != nil {
		return s.DeleteFunc(ctx, orgID, id)
	}
	return nil
}

func (s *MediaService) PublicURL(media entities.Media) string {
	if s.PublicURLFunc != nil {
		return s.PublicURLFunc(media)
	}
	if media.Status == entities.MediaStatusReady {
		return "https://media.example.com/" + media.ObjectKey
	}
	return ""
}
