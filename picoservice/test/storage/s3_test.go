package storagetest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"picoservice/internal/storage"
)

func TestNewMediaStoreValidation(t *testing.T) {
	valid := storage.Config{
		Endpoint:        "https://s3.us-west-004.backblazeb2.com",
		Region:          "us-west-004",
		Bucket:          "media-bucket",
		AccessKeyID:     "key-id",
		SecretAccessKey: "app-key",
	}
	tests := []struct {
		name   string
		mutate func(*storage.Config)
	}{
		{name: "valid"},
		{name: "missing endpoint", mutate: func(c *storage.Config) { c.Endpoint = "" }},
		{name: "invalid endpoint", mutate: func(c *storage.Config) { c.Endpoint = "not-a-url" }},
		{name: "missing region", mutate: func(c *storage.Config) { c.Region = "" }},
		{name: "missing bucket", mutate: func(c *storage.Config) { c.Bucket = "" }},
		{name: "missing key", mutate: func(c *storage.Config) { c.AccessKeyID = "" }},
		{name: "missing secret", mutate: func(c *storage.Config) { c.SecretAccessKey = "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid
			if tt.mutate != nil {
				tt.mutate(&cfg)
			}
			_, err := storage.NewMediaStore(cfg)
			if tt.mutate == nil && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.mutate != nil && err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestCopyObjectMetadataReplacesResponseHeaders(t *testing.T) {
	var received *http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r.Clone(context.Background())
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `<CopyObjectResult><ETag>"etag"</ETag></CopyObjectResult>`)
	}))
	defer server.Close()

	store, err := storage.NewMediaStore(storage.Config{
		Endpoint:        server.URL,
		Region:          "us-east-1",
		Bucket:          "media-bucket",
		AccessKeyID:     "key-id",
		SecretAccessKey: "app-key",
		HTTPClient:      server.Client(),
	})
	if err != nil {
		t.Fatalf("create store: %v", err)
	}

	if err := store.CopyObjectMetadata(
		context.Background(),
		"media/org-1/key",
		"application/pdf",
		`attachment; filename="key"; filename*=UTF-8''key`,
	); err != nil {
		t.Fatalf("copy metadata: %v", err)
	}
	if received == nil {
		t.Fatal("expected a request")
	}
	if got, want := received.Method, http.MethodPut; got != want {
		t.Fatalf("expected method %q, got %q", want, got)
	}
	if got, want := received.Header.Get("X-Amz-Metadata-Directive"), "REPLACE"; got != want {
		t.Fatalf("expected metadata directive %q, got %q", want, got)
	}
	if got, want := received.Header.Get("Content-Type"), "application/pdf"; got != want {
		t.Fatalf("expected content type %q, got %q", want, got)
	}
	if got, want := received.Header.Get("Content-Disposition"), `attachment; filename="key"; filename*=UTF-8''key`; got != want {
		t.Fatalf("expected content disposition %q, got %q", want, got)
	}
	if got := received.Header.Get("X-Amz-Copy-Source"); !strings.Contains(got, "media-bucket/media/org-1/key") {
		t.Fatalf("unexpected copy source %q", got)
	}

	// Auto disposition removes the response header.
	if err := store.CopyObjectMetadata(context.Background(), "media/org-1/key", "application/pdf", ""); err != nil {
		t.Fatalf("clear metadata: %v", err)
	}
	if got := received.Header.Get("Content-Disposition"); got != "" {
		t.Fatalf("expected no Content-Disposition, got %q", got)
	}
}

func TestPresignUploadSignsSizeAndType(t *testing.T) {
	store, err := storage.NewMediaStore(storage.Config{
		Endpoint:        "https://s3.us-west-004.backblazeb2.com",
		Region:          "us-west-004",
		Bucket:          "media-bucket",
		AccessKeyID:     "key-id",
		SecretAccessKey: "app-key",
	})
	if err != nil {
		t.Fatalf("create store: %v", err)
	}

	rawURL, headers, expiresAt, err := store.PresignUpload(
		context.Background(),
		"media/org-1/key",
		"video/mp4",
		1024,
		15*time.Minute,
		`attachment; filename="key"`,
	)
	if err != nil {
		t.Fatalf("presign: %v", err)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse URL: %v", err)
	}
	if got, want := parsed.Host, "s3.us-west-004.backblazeb2.com"; got != want {
		t.Fatalf("expected host %q, got %q", want, got)
	}
	if got, want := parsed.Path, "/media-bucket/media/org-1/key"; got != want {
		t.Fatalf("expected path %q, got %q", want, got)
	}
	signed := parsed.Query().Get("X-Amz-SignedHeaders")
	if !strings.Contains(signed, "content-type") ||
		!strings.Contains(signed, "content-length") ||
		!strings.Contains(signed, "content-disposition") {
		t.Fatalf("expected signed content headers, got %q", signed)
	}
	if got, want := headers["Content-Type"], "video/mp4"; got != want {
		t.Fatalf("expected Content-Type header %q, got %q", want, got)
	}
	if got, want := headers["Content-Length"], "1024"; got != want {
		t.Fatalf("expected Content-Length header %q, got %q", want, got)
	}
	if got, want := headers["Content-Disposition"], `attachment; filename="key"`; got != want {
		t.Fatalf("expected Content-Disposition header %q, got %q", want, got)
	}
	if expiresAt.Before(time.Now().UTC().Add(14 * time.Minute)) {
		t.Fatalf("unexpected presign expiry: %v", expiresAt)
	}
}

func TestHeadMissingAndFound(t *testing.T) {
	var found bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !found {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`<?xml version="1.0"?><Error><Code>NoSuchKey</Code></Error>`))
			return
		}
		w.Header().Set("Content-Length", "123")
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	store, err := storage.NewMediaStore(storage.Config{
		Endpoint:        server.URL,
		Region:          "us-west-004",
		Bucket:          "media-bucket",
		AccessKeyID:     "key-id",
		SecretAccessKey: "app-key",
		HTTPClient:      server.Client(),
	})
	if err != nil {
		t.Fatalf("create store: %v", err)
	}

	size, contentType, _, exists, err := store.Head(context.Background(), "media/org-1/key")
	if err != nil {
		t.Fatalf("head missing object: %v", err)
	}
	if exists || size != 0 || contentType != "" {
		t.Fatalf("expected missing object, got exists=%v size=%d type=%q", exists, size, contentType)
	}

	found = true
	size, contentType, lastModified, exists, err := store.Head(context.Background(), "media/org-1/key")
	if err != nil {
		t.Fatalf("head object: %v", err)
	}
	if !exists || size != 123 || contentType != "video/mp4" || lastModified.IsZero() {
		t.Fatalf("unexpected head result: exists=%v size=%d type=%q modified=%v", exists, size, contentType, lastModified)
	}
}

func TestDeleteAllVersions(t *testing.T) {
	lists := 0
	var deleteBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Query().Has("versions"):
			lists++
			if lists > 1 {
				_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><ListVersionsResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>media-bucket</Name><IsTruncated>false</IsTruncated></ListVersionsResult>`)
				return
			}
			_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<ListVersionsResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Name>media-bucket</Name>
  <IsTruncated>false</IsTruncated>
  <Version><Key>media/org-1/key</Key><VersionId>v1</VersionId><IsLatest>true</IsLatest><Size>10</Size></Version>
  <Version><Key>media/org-1/key</Key><VersionId>v2</VersionId><IsLatest>false</IsLatest><Size>10</Size></Version>
  <DeleteMarker><Key>media/org-1/key</Key><VersionId>d1</VersionId><IsLatest>false</IsLatest></DeleteMarker>
</ListVersionsResult>`)
		case r.Method == http.MethodPost && r.URL.Query().Has("delete"):
			body, _ := io.ReadAll(r.Body)
			deleteBody = string(body)
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><DeleteResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></DeleteResult>`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)

	store, err := storage.NewMediaStore(storage.Config{
		Endpoint:        server.URL,
		Region:          "us-west-004",
		Bucket:          "media-bucket",
		AccessKeyID:     "key-id",
		SecretAccessKey: "app-key",
		HTTPClient:      server.Client(),
	})
	if err != nil {
		t.Fatalf("create store: %v", err)
	}

	if err := store.DeleteAllVersions(context.Background(), "media/org-1/key"); err != nil {
		t.Fatalf("delete all versions: %v", err)
	}
	for _, versionID := range []string{"v1", "v2", "d1"} {
		if !strings.Contains(deleteBody, versionID) {
			t.Fatalf("expected delete body to contain %q, got %q", versionID, deleteBody)
		}
	}
}

func TestDeleteCurrentVersionRestoresPrevious(t *testing.T) {
	var deleteBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Query().Has("versions"):
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?>
<ListVersionsResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Name>media-bucket</Name>
  <IsTruncated>false</IsTruncated>
  <Version><Key>media/org-1/key</Key><VersionId>v-new</VersionId><IsLatest>true</IsLatest><Size>10</Size></Version>
  <Version><Key>media/org-1/key</Key><VersionId>v-old</VersionId><IsLatest>false</IsLatest><Size>10</Size></Version>
</ListVersionsResult>`)
		case r.Method == http.MethodPost && r.URL.Query().Has("delete"):
			body, _ := io.ReadAll(r.Body)
			deleteBody = string(body)
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><DeleteResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></DeleteResult>`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)

	store, err := storage.NewMediaStore(storage.Config{
		Endpoint:        server.URL,
		Region:          "us-west-004",
		Bucket:          "media-bucket",
		AccessKeyID:     "key-id",
		SecretAccessKey: "app-key",
		HTTPClient:      server.Client(),
	})
	if err != nil {
		t.Fatalf("create store: %v", err)
	}

	if err := store.DeleteCurrentVersion(context.Background(), "media/org-1/key"); err != nil {
		t.Fatalf("delete current version: %v", err)
	}
	if !strings.Contains(deleteBody, "v-new") || strings.Contains(deleteBody, "v-old") {
		t.Fatalf("expected only the current version to be deleted, got %q", deleteBody)
	}
}
