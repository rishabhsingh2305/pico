package app

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"picoservice/internal/cdn"
	"picoservice/internal/dao/mongodb"
	"picoservice/internal/services"
	"picoservice/internal/storage"
)

const (
	mediaS3EndpointEnv       = "MEDIA_S3_ENDPOINT"
	mediaS3RegionEnv         = "MEDIA_S3_REGION"
	mediaS3BucketEnv         = "MEDIA_S3_BUCKET"
	mediaS3KeyIDEnv          = "MEDIA_S3_KEY_ID"
	mediaS3ApplicationKeyEnv = "MEDIA_S3_APPLICATION_KEY"
	mediaCDNBaseURLEnv       = "MEDIA_CDN_BASE_URL"
)

// MediaConfig contains the object storage and public CDN settings for media.
type MediaConfig struct {
	S3Endpoint       string
	S3Region         string
	S3Bucket         string
	S3KeyID          string
	S3ApplicationKey string
	CDNBaseURL       string
	BunnyAPIKey      string
}

// MediaCleanupConfigFromEnv reads the settings required by the media cleanup
// job.
func MediaCleanupConfigFromEnv() (MediaConfig, error) {
	return mediaConfigFromEnv()
}

func mediaConfigFromEnv() (MediaConfig, error) {
	cfg := MediaConfig{
		S3Endpoint:       strings.TrimRight(strings.TrimSpace(os.Getenv(mediaS3EndpointEnv)), "/"),
		S3Region:         strings.TrimSpace(os.Getenv(mediaS3RegionEnv)),
		S3Bucket:         strings.TrimSpace(os.Getenv(mediaS3BucketEnv)),
		S3KeyID:          strings.TrimSpace(os.Getenv(mediaS3KeyIDEnv)),
		S3ApplicationKey: strings.TrimSpace(os.Getenv(mediaS3ApplicationKeyEnv)),
		CDNBaseURL:       strings.TrimRight(strings.TrimSpace(os.Getenv(mediaCDNBaseURLEnv)), "/"),
		BunnyAPIKey:      strings.TrimSpace(os.Getenv(bunnyAPIKeyEnv)),
	}
	if err := cfg.validate(); err != nil {
		return MediaConfig{}, err
	}
	return cfg, nil
}

func (c MediaConfig) validate() error {
	if err := validateBaseURL(mediaS3EndpointEnv, c.S3Endpoint); err != nil {
		return err
	}
	if c.S3Region == "" {
		return fmt.Errorf("%s is not set", mediaS3RegionEnv)
	}
	if c.S3Bucket == "" {
		return fmt.Errorf("%s is not set", mediaS3BucketEnv)
	}
	if c.S3KeyID == "" {
		return fmt.Errorf("%s is not set", mediaS3KeyIDEnv)
	}
	if c.S3ApplicationKey == "" {
		return fmt.Errorf("%s is not set", mediaS3ApplicationKeyEnv)
	}
	if err := validateBaseURL(mediaCDNBaseURLEnv, c.CDNBaseURL); err != nil {
		return err
	}
	if c.BunnyAPIKey == "" {
		return fmt.Errorf("%s is not set", bunnyAPIKeyEnv)
	}
	return nil
}

// NewMediaCleanupJob wires object storage, the CDN purger, and the media store
// into a bounded cleanup job.
func NewMediaCleanupJob(db *mongodb.Client, cfg MediaConfig) (*services.MediaCleanupJob, error) {
	if db == nil {
		return nil, errors.New("app: mongodb client is required")
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("app: invalid media config: %w", err)
	}

	objects, err := storage.NewMediaStore(storage.Config{
		Endpoint:        cfg.S3Endpoint,
		Region:          cfg.S3Region,
		Bucket:          cfg.S3Bucket,
		AccessKeyID:     cfg.S3KeyID,
		SecretAccessKey: cfg.S3ApplicationKey,
	})
	if err != nil {
		return nil, fmt.Errorf("app: create media store: %w", err)
	}
	purger, err := cdn.NewBunnyPurger(cdn.BunnyConfig{APIKey: cfg.BunnyAPIKey})
	if err != nil {
		return nil, fmt.Errorf("app: create media purger: %w", err)
	}

	store := mongodb.NewMediaStore(db)
	deleter := services.NewMediaDeleter(store, objects, purger, cfg.CDNBaseURL)
	return services.NewMediaCleanupJob(store, deleter, time.Now), nil
}
