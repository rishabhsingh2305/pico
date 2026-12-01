package apptest

import (
	"slices"
	"strings"
	"testing"

	"picoservice/internal/app"
)

func TestConfigFromEnv(t *testing.T) {
	validSecret := strings.Repeat("s", 32)

	tests := []struct {
		name         string
		secret       string
		baseURL      string
		shortBaseURL string
		bunnyAPIKey  string
		corsOrigins  string
		from         string
		smtpAddr     string
		username     string
		password     string
		wantOrigins  []string
		wantErr      bool
	}{
		{
			name:        "valid with cors origins",
			secret:      validSecret,
			baseURL:     "https://api.example.com",
			corsOrigins: "http://localhost:5173, https://app.example.com/",
			from:        "noreply@example.com",
			smtpAddr:    "smtp.example.com:587",
			wantOrigins: []string{"http://localhost:5173", "https://app.example.com"},
		},
		{
			name:        "cors allow all",
			secret:      validSecret,
			baseURL:     "https://api.example.com",
			corsOrigins: "*",
			from:        "noreply@example.com",
			smtpAddr:    "smtp.example.com:587",
			wantOrigins: []string{"*"},
		},
		{
			name:        "invalid cors origin",
			secret:      validSecret,
			baseURL:     "https://api.example.com",
			corsOrigins: "not-a-url",
			from:        "noreply@example.com",
			smtpAddr:    "smtp.example.com:587",
			wantErr:     true,
		},
		{
			name:        "cors origin with path",
			secret:      validSecret,
			baseURL:     "https://api.example.com",
			corsOrigins: "https://app.example.com/app",
			from:        "noreply@example.com",
			smtpAddr:    "smtp.example.com:587",
			wantErr:     true,
		},
		{
			name:     "valid without auth",
			secret:   validSecret,
			baseURL:  "http://localhost:8080/",
			from:     "dev@example.com",
			smtpAddr: "localhost:1025",
		},
		{
			name:     "valid with auth",
			secret:   validSecret,
			baseURL:  "https://api.example.com",
			from:     "noreply@example.com",
			smtpAddr: "smtp.example.com:587",
			username: "user",
			password: "password",
		},
		{
			name:         "valid short link settings",
			secret:       validSecret,
			baseURL:      "https://api.example.com",
			shortBaseURL: "https://link.uppixl.com/",
			bunnyAPIKey:  "bunny-key",
			from:         "noreply@example.com",
			smtpAddr:     "smtp.example.com:587",
		},
		{
			name:        "bunny key without short base",
			secret:      validSecret,
			baseURL:     "https://api.example.com",
			bunnyAPIKey: "bunny-key",
			from:        "noreply@example.com",
			smtpAddr:    "smtp.example.com:587",
		},
		{
			name:         "short base with path",
			secret:       validSecret,
			baseURL:      "https://api.example.com",
			shortBaseURL: "https://link.uppixl.com/s",
			bunnyAPIKey:  "bunny-key",
			from:         "noreply@example.com",
			smtpAddr:     "smtp.example.com:587",
			wantErr:      true,
		},
		{
			name:     "short secret",
			secret:   "short",
			baseURL:  "https://api.example.com",
			from:     "noreply@example.com",
			smtpAddr: "smtp.example.com:587",
			wantErr:  true,
		},
		{
			name:     "invalid base url",
			secret:   validSecret,
			baseURL:  "not-a-url",
			from:     "noreply@example.com",
			smtpAddr: "smtp.example.com:587",
			wantErr:  true,
		},
		{
			name:     "base url with query",
			secret:   validSecret,
			baseURL:  "https://api.example.com?x=1",
			from:     "noreply@example.com",
			smtpAddr: "smtp.example.com:587",
			wantErr:  true,
		},
		{
			name:     "missing from",
			secret:   validSecret,
			baseURL:  "https://api.example.com",
			smtpAddr: "smtp.example.com:587",
			wantErr:  true,
		},
		{
			name:     "invalid from",
			secret:   validSecret,
			baseURL:  "https://api.example.com",
			from:     "not-an-email",
			smtpAddr: "smtp.example.com:587",
			wantErr:  true,
		},
		{
			name:    "missing smtp address",
			secret:  validSecret,
			baseURL: "https://api.example.com",
			from:    "noreply@example.com",
			wantErr: true,
		},
		{
			name:     "bad smtp address",
			secret:   validSecret,
			baseURL:  "https://api.example.com",
			from:     "noreply@example.com",
			smtpAddr: "smtp.example.com",
			wantErr:  true,
		},
		{
			name:     "username without password",
			secret:   validSecret,
			baseURL:  "https://api.example.com",
			from:     "noreply@example.com",
			smtpAddr: "smtp.example.com:587",
			username: "user",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setMediaEnv(t)
			t.Setenv("JWT_SECRET", tt.secret)
			t.Setenv("PUBLIC_BASE_URL", tt.baseURL)
			t.Setenv("SHORT_BASE_URL", tt.shortBaseURL)
			bunnyKey := tt.bunnyAPIKey
			if bunnyKey == "" {
				bunnyKey = "bunny-key"
			}
			t.Setenv("BUNNY_API_KEY", bunnyKey)
			t.Setenv("CORS_ALLOWED_ORIGINS", tt.corsOrigins)
			t.Setenv("EMAIL_FROM", tt.from)
			t.Setenv("SMTP_ADDR", tt.smtpAddr)
			t.Setenv("SMTP_USERNAME", tt.username)
			t.Setenv("SMTP_PASSWORD", tt.password)

			cfg, err := app.ConfigFromEnv()
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got, want := cfg.PublicBaseURL, strings.TrimRight(tt.baseURL, "/"); got != want {
				t.Fatalf("expected base URL %q, got %q", want, got)
			}
			if got, want := cfg.ShortBaseURL, strings.TrimRight(tt.shortBaseURL, "/"); got != want {
				t.Fatalf("expected short base URL %q, got %q", want, got)
			}
			if !slices.Equal(cfg.CORSAllowedOrigins, tt.wantOrigins) {
				t.Fatalf("expected CORS origins %v, got %v", tt.wantOrigins, cfg.CORSAllowedOrigins)
			}
			if got, want := cfg.Media.S3Bucket, "media-bucket"; got != want {
				t.Fatalf("expected media bucket %q, got %q", want, got)
			}
		})
	}
}

func setMediaEnv(t *testing.T) {
	t.Helper()
	t.Setenv("MEDIA_S3_ENDPOINT", "https://s3.us-west-004.backblazeb2.com")
	t.Setenv("MEDIA_S3_REGION", "us-west-004")
	t.Setenv("MEDIA_S3_BUCKET", "media-bucket")
	t.Setenv("MEDIA_S3_KEY_ID", "media-key-id")
	t.Setenv("MEDIA_S3_APPLICATION_KEY", "media-application-key")
	t.Setenv("MEDIA_CDN_BASE_URL", "https://media.example.com")
}

func TestAllowedOriginsFallback(t *testing.T) {
	cfg := app.Config{PublicBaseURL: "http://localhost:5173"}

	if got, want := cfg.AllowedOrigins(), []string{"http://localhost:5173"}; !slices.Equal(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}
