// Package app wires the application's DAO implementations, services, and routes
// for the Lambda and local server entrypoints.
package app

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"picoservice/internal/authz"
	"picoservice/internal/cdn"
	"picoservice/internal/dao/mongodb"
	"picoservice/internal/email"
	"picoservice/internal/routes"
	"picoservice/internal/services"
	"picoservice/internal/storage"
)

// New builds the application handler from the configured MongoDB client and
// authentication settings.
func New(logger *slog.Logger, db *mongodb.Client, cfg Config) (http.Handler, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if db == nil {
		return nil, errors.New("app: mongodb client is required")
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("app: invalid config: %w", err)
	}

	userStore := mongodb.NewUserStore(db)
	orgStore := mongodb.NewOrgStore(db)
	membershipStore := mongodb.NewMembershipStore(db)
	projectStore := mongodb.NewProjectStore(db)
	expenseStore := mongodb.NewExpenseStore(db)
	linkStore := mongodb.NewLinkStore(db)
	credentialStore := mongodb.NewCredentialStore(db)
	mediaStore := mongodb.NewMediaStore(db)

	tokens, err := services.NewVerificationTokens(cfg.JWTSecret)
	if err != nil {
		return nil, fmt.Errorf("app: create verification tokens: %w", err)
	}
	mailer, err := email.NewSMTP(email.Config{
		Addr:     cfg.SMTPAddr,
		Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword,
		From:     cfg.EmailFrom,
	})
	if err != nil {
		return nil, fmt.Errorf("app: create mailer: %w", err)
	}
	verification := services.NewEmailVerificationService(userStore, tokens, mailer, cfg.PublicBaseURL)

	policy, err := authz.Load()
	if err != nil {
		return nil, fmt.Errorf("app: load authz policy: %w", err)
	}

	hasher := services.NewBcryptHasher()
	userService := services.NewUserService(userStore, hasher, verification)
	orgService := services.NewOrgService(orgStore, membershipStore)
	membershipService := services.NewMembershipService(membershipStore, orgStore, userStore, policy)
	roleResolver := services.NewOrgRoleResolver(membershipStore, orgStore)
	authService, err := services.NewAuthService(userStore, hasher, cfg.JWTSecret, roleResolver)
	if err != nil {
		return nil, fmt.Errorf("app: create auth service: %w", err)
	}
	projectService := services.NewProjectService(projectStore)
	expenseService := services.NewExpenseService(expenseStore, projectStore)
	linkService := services.NewLinkService(linkStore)
	linkAnalyticsStore := mongodb.NewLinkAnalyticsStore(db)
	linkStatsReader := services.NewLinkStatsReader(linkAnalyticsStore)
	analyticsStore := mongodb.NewAnalyticsStore(db)
	analyticsSourceService := services.NewAnalyticsSourceService(analyticsStore)
	analyticsStatsReader := services.NewAnalyticsStatsReader(analyticsStore)
	credentialService := services.NewCredentialService(credentialStore, orgStore, projectStore, expenseStore)

	mediaObjects, err := storage.NewMediaStore(storage.Config{
		Endpoint:        cfg.Media.S3Endpoint,
		Region:          cfg.Media.S3Region,
		Bucket:          cfg.Media.S3Bucket,
		AccessKeyID:     cfg.Media.S3KeyID,
		SecretAccessKey: cfg.Media.S3ApplicationKey,
	})
	if err != nil {
		return nil, fmt.Errorf("app: create media object store: %w", err)
	}
	purger, err := cdn.NewBunnyPurger(cdn.BunnyConfig{APIKey: cfg.Media.BunnyAPIKey})
	if err != nil {
		return nil, fmt.Errorf("app: create bunny purger: %w", err)
	}
	mediaDeleter := services.NewMediaDeleter(mediaStore, mediaObjects, purger, cfg.Media.CDNBaseURL)
	mediaService := services.NewMediaService(mediaStore, mediaObjects, mediaDeleter, cfg.Media.CDNBaseURL)

	deps := routes.Deps{
		Logger:           logger,
		Pinger:           db,
		Users:            userService,
		Auth:             authService,
		Orgs:             orgService,
		Memberships:      membershipService,
		Projects:         projectService,
		Expenses:         expenseService,
		Links:            linkService,
		Media:            mediaService,
		LinkAnalytics:    linkStatsReader,
		AnalyticsSources: analyticsSourceService,
		AnalyticsStats:   analyticsStatsReader,
		ShortBaseURL:     cfg.ShortBaseURL,
		Credentials:      credentialService,
		Policy:           policy,
		SecureCookies:    strings.HasPrefix(cfg.PublicBaseURL, "https://"),
		AllowedOrigins:   cfg.AllowedOrigins(),
	}
	if cfg.ShortBaseURL != "" {
		deps.LinkPurger = purger
	}

	return routes.New(deps)
}
