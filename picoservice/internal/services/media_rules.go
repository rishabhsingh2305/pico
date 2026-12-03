package services

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"picoservice/internal/entities"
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
	mediaUpdateTimeout   = 8 * time.Second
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

func normalizeMediaDisposition(raw entities.MediaDisposition) (entities.MediaDisposition, error) {
	switch strings.ToLower(strings.TrimSpace(string(raw))) {
	case "", string(entities.MediaDispositionAuto):
		return entities.MediaDispositionAuto, nil
	case string(entities.MediaDispositionInline):
		return entities.MediaDispositionInline, nil
	case string(entities.MediaDispositionAttachment):
		return entities.MediaDispositionAttachment, nil
	default:
		return "", &validation.Error{
			Field:   "disposition",
			Message: `disposition must be "auto", "inline", or "attachment"`,
		}
	}
}

// mediaContentDisposition builds the object's Content-Disposition header. Auto
// leaves the header unset so browsers use the content type.
func mediaContentDisposition(disposition entities.MediaDisposition, name string) string {
	switch disposition {
	case entities.MediaDispositionInline:
		return "inline" + mediaFilenameParams(name)
	case entities.MediaDispositionAttachment:
		return "attachment" + mediaFilenameParams(name)
	default:
		return ""
	}
}

func mediaFilenameParams(name string) string {
	base := path.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if base == "" || base == "." || base == "/" {
		base = "file"
	}

	fallback := asciiFilenameFallback(base)
	encoded := url.PathEscape(base)
	encoded = strings.NewReplacer(
		"'", "%27",
		"(", "%28",
		")", "%29",
		"*", "%2A",
	).Replace(encoded)

	return fmt.Sprintf(`; filename="%s"; filename*=UTF-8''%s`, fallback, encoded)
}

func asciiFilenameFallback(name string) string {
	var builder strings.Builder
	for _, r := range name {
		if r == '"' || r == '\\' || r < 32 || r > 126 {
			builder.WriteByte('_')
			continue
		}
		builder.WriteRune(r)
	}
	if builder.Len() == 0 {
		return "file"
	}
	return builder.String()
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
