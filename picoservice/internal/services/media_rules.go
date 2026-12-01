package services

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"slices"
	"strings"
	"time"

	"picoservice/internal/validation"
)

const (
	mediaMaxUploadBytes  = 1 << 30
	mediaUploadURLTTL    = 15 * time.Minute
	mediaPendingTTL      = 24 * time.Hour
	mediaCleanupBatch    = 100
	mediaCleanupMax      = 500
	mediaDeleteTimeout   = 8 * time.Second
	mediaCompleteTimeout = 8 * time.Second
	mediaUploadClockSkew = 5 * time.Second
	mediaKeyRandomBytes  = 16
)

// normalizeMediaTags lowercases, trims, validates, deduplicates, and sorts
// media tags. At least one tag is required; the file extension is expected to
// be one of them.
func normalizeMediaTags(tags []string) ([]string, error) {
	if len(tags) == 0 {
		return nil, &validation.Error{Field: "tags", Message: "tags must contain at least one item, including the file extension"}
	}

	seen := make(map[string]struct{}, len(tags))
	normalized := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.ToLower(strings.TrimSpace(raw))
		if tag == "" {
			return nil, &validation.Error{Field: "tags", Message: "tags must not contain empty values"}
		}
		if len(tag) > tagMaxLength {
			return nil, &validation.Error{Field: "tags", Message: "each tag must be at most 32 characters"}
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		normalized = append(normalized, tag)
	}
	if len(normalized) > maxTags {
		return nil, &validation.Error{Field: "tags", Message: "tags must contain at most 20 items"}
	}
	slices.Sort(normalized)
	return normalized, nil
}

// normalizeMediaTagFilter lowercases and deduplicates media tag filters.
func normalizeMediaTagFilter(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	filter := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.ToLower(strings.TrimSpace(raw))
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		filter = append(filter, tag)
	}
	slices.Sort(filter)
	return filter
}

func validateMediaContentType(raw string) (string, error) {
	contentType := strings.TrimSpace(raw)
	if contentType == "" {
		return "", &validation.Error{Field: "contentType", Message: "contentType is required"}
	}
	if len(contentType) > 255 {
		return "", &validation.Error{Field: "contentType", Message: "contentType must be at most 255 characters"}
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "", &validation.Error{Field: "contentType", Message: "contentType must be a valid media type"}
	}
	formatted := mime.FormatMediaType(mediaType, params)
	if formatted == "" {
		formatted = mediaType
	}
	return formatted, nil
}

func validateMediaSize(size int64) error {
	if size <= 0 {
		return &validation.Error{Field: "size", Message: "size must be positive"}
	}
	if size > mediaMaxUploadBytes {
		return &validation.Error{Field: "size", Message: "size must be at most 1 GiB"}
	}
	return nil
}

func normalizeMediaExpiry(expiresAt *time.Time) (*time.Time, error) {
	if expiresAt == nil {
		return nil, nil
	}
	expiry := expiresAt.UTC()
	if !expiry.After(time.Now().UTC()) {
		return nil, &validation.Error{Field: "expiresAt", Message: "expiresAt must be in the future"}
	}
	return &expiry, nil
}

func newMediaObjectKey(orgID string) (string, error) {
	random := make([]byte, mediaKeyRandomBytes)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate media key: %w", err)
	}
	return "media/" + orgID + "/" + hex.EncodeToString(random), nil
}

func mediaPublicURL(baseURL, objectKey string) string {
	return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(objectKey, "/")
}
