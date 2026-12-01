package mongodbtest

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	drivermongo "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"picoservice/internal/dao"
	"picoservice/internal/dao/mongodb"
	"picoservice/internal/entities"
)

var integrationCollections = []string{
	"users", "orgs", "memberships", "projects", "expenses", "links",
	"credentials", "link_clicks_hourly", "link_analytics_state",
	"analytics_sources", "analytics_captures_hourly", "media",
}

func TestStoresIntegration(t *testing.T) {
	uri := os.Getenv("MONGODB_TEST_URI")
	if uri == "" {
		t.Skip("set MONGODB_TEST_URI to run MongoDB integration tests")
	}

	database := os.Getenv("MONGODB_TEST_DATABASE")
	if database == "" {
		database = "picoservice_test"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	raw, err := drivermongo.Connect(options.Client().
		ApplyURI(uri).
		SetServerSelectionTimeout(5 * time.Second).
		SetConnectTimeout(5 * time.Second))
	if err != nil {
		t.Fatalf("connect raw client: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := clearCollections(cleanupCtx, raw, database); err != nil {
			t.Errorf("clear test collections: %v", err)
		}
		if err := raw.Disconnect(cleanupCtx); err != nil {
			t.Errorf("disconnect raw client: %v", err)
		}
	})

	if err := clearCollections(ctx, raw, database); err != nil {
		t.Fatalf("clear test collections: %v", err)
	}

	client, err := mongodb.New(mongodb.Config{URI: uri, Database: database})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := client.Close(cleanupCtx); err != nil {
			t.Errorf("close client: %v", err)
		}
	})

	if err := client.EnsureIndexes(ctx); err != nil {
		t.Fatalf("ensure indexes: %v", err)
	}
	if err := client.EnsureIndexes(ctx); err != nil {
		t.Fatalf("ensure indexes twice: %v", err)
	}

	now := time.Now().UTC()

	userStore := mongodb.NewUserStore(client)
	user, err := userStore.Insert(ctx, entities.User{
		Name:      "Ada",
		Email:     "ada@example.com",
		CreatedAt: now,
		UpdatedAt: now,
	}, "password-hash")
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	if _, err := userStore.Insert(ctx, entities.User{
		Name:      "Duplicate",
		Email:     "ada@example.com",
		CreatedAt: now,
		UpdatedAt: now,
	}, "password-hash"); !errors.Is(err, entities.ErrEmailTaken) {
		t.Fatalf("expected ErrEmailTaken, got %v", err)
	}

	hash, err := userStore.PasswordHash(ctx, user.ID)
	if err != nil {
		t.Fatalf("get password hash: %v", err)
	}
	if got, want := hash, "password-hash"; got != want {
		t.Fatalf("expected hash %q, got %q", want, got)
	}

	foundByEmail, err := userStore.FindByEmail(ctx, "ada@example.com")
	if err != nil {
		t.Fatalf("find user by email: %v", err)
	}
	if foundByEmail.ID != user.ID {
		t.Fatalf("expected user %q, got %q", user.ID, foundByEmail.ID)
	}

	otpExpires := now.Add(10 * time.Minute)
	if err := userStore.SetVerificationOTP(ctx, user.ID, "otp-hash", otpExpires); err != nil {
		t.Fatalf("set verification otp: %v", err)
	}
	otp, err := userStore.VerificationOTP(ctx, user.Email)
	if err != nil {
		t.Fatalf("get verification otp: %v", err)
	}
	if got, want := otp.Hash, "otp-hash"; got != want {
		t.Fatalf("expected otp hash %q, got %q", want, got)
	}
	if otp.Attempts != 0 {
		t.Fatalf("expected zero attempts, got %d", otp.Attempts)
	}
	if !otp.ExpiresAt.Equal(otpExpires) {
		t.Fatalf("expected expiry %v, got %v", otpExpires, otp.ExpiresAt)
	}
	if attempts, err := userStore.IncrementVerificationOTPAttempts(ctx, user.ID); err != nil {
		t.Fatalf("increment otp attempts: %v", err)
	} else if attempts != 1 {
		t.Fatalf("expected one attempt, got %d", attempts)
	}
	if err := userStore.ClearVerificationOTP(ctx, user.ID); err != nil {
		t.Fatalf("clear verification otp: %v", err)
	}
	otp, err = userStore.VerificationOTP(ctx, user.Email)
	if err != nil {
		t.Fatalf("get cleared verification otp: %v", err)
	}
	if otp.Hash != "" {
		t.Fatalf("expected the otp to be cleared, got %q", otp.Hash)
	}

	verified, err := userStore.MarkEmailVerified(ctx, user.ID, user.Email, now)
	if err != nil {
		t.Fatalf("mark email verified: %v", err)
	}
	if !verified.EmailVerified || verified.EmailVerifiedAt == nil {
		t.Fatalf("expected verified user, got %+v", verified)
	}

	sentAt := now.Add(time.Minute)
	if err := userStore.SetVerificationSentAt(ctx, user.ID, sentAt); err != nil {
		t.Fatalf("set verification sent time: %v", err)
	}
	reloaded, err := userStore.FindByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("reload user: %v", err)
	}
	if reloaded.VerificationSentAt == nil || !reloaded.VerificationSentAt.Equal(sentAt) {
		t.Fatalf("expected verification sent time %v, got %v", sentAt, reloaded.VerificationSentAt)
	}

	updatedUser, err := userStore.Update(ctx, user.ID, "Ada Lovelace", user.Email, false, now.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("update user: %v", err)
	}
	if updatedUser.EmailVerified || updatedUser.EmailVerifiedAt != nil {
		t.Fatalf("expected verification to be cleared, got %+v", updatedUser)
	}

	temporary, err := userStore.Insert(ctx, entities.User{
		Name:      "Temporary",
		Email:     "temporary@example.com",
		CreatedAt: now,
		UpdatedAt: now,
	}, "password-hash")
	if err != nil {
		t.Fatalf("insert temporary user: %v", err)
	}
	if err := userStore.Delete(ctx, temporary.ID); err != nil {
		t.Fatalf("delete temporary user: %v", err)
	}
	if _, err := userStore.FindByID(ctx, temporary.ID); !errors.Is(err, entities.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}

	orgStore := mongodb.NewOrgStore(client)
	org, err := orgStore.Insert(ctx, entities.Org{
		Name:      "Acme",
		UserID:    user.ID,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("insert org: %v", err)
	}
	ownerID, found, err := orgStore.OwnerID(ctx, org.ID)
	if err != nil {
		t.Fatalf("get org owner: %v", err)
	}
	if !found || ownerID != user.ID {
		t.Fatalf("expected owner %q, got %q (found %t)", user.ID, ownerID, found)
	}

	membershipStore := mongodb.NewMembershipStore(client)
	if err := membershipStore.AddOwner(ctx, org.ID, user.ID); err != nil {
		t.Fatalf("add owner membership: %v", err)
	}
	if err := membershipStore.AddOwner(ctx, org.ID, user.ID); !errors.Is(err, entities.ErrAlreadyMember) {
		t.Fatalf("expected ErrAlreadyMember, got %v", err)
	}

	orgIDs, err := membershipStore.ListOrgIDsByUser(ctx, user.ID, 20, 0)
	if err != nil {
		t.Fatalf("list user orgs: %v", err)
	}
	if got, want := len(orgIDs), 1; got != want {
		t.Fatalf("expected %d org, got %d", want, got)
	}
	if orgIDs[0] != org.ID {
		t.Fatalf("expected org %q, got %q", org.ID, orgIDs[0])
	}

	roles := map[string]string{
		entities.FeatureProject: entities.FeatureRoleViewer,
		entities.FeatureExpense: entities.FeatureRoleEditor,
	}
	if err := membershipStore.UpdateRoles(ctx, org.ID, user.ID, roles); err != nil {
		t.Fatalf("update roles: %v", err)
	}
	memberships, err := membershipStore.ListByUser(ctx, user.ID, 10)
	if err != nil {
		t.Fatalf("list user memberships: %v", err)
	}
	if got, want := len(memberships), 1; got != want {
		t.Fatalf("expected %d membership, got %d", want, got)
	}
	if got, want := memberships[0].Roles[entities.FeatureExpense], entities.FeatureRoleEditor; got != want {
		t.Fatalf("expected expense role %q, got %q", want, got)
	}
	if got, want := memberships[0].Roles[entities.FeatureProject], entities.FeatureRoleViewer; got != want {
		t.Fatalf("expected project role %q, got %q", want, got)
	}

	legacyUserID := "legacy-user"
	if _, err := raw.Database(database).Collection("memberships").InsertOne(ctx, bson.M{
		"_id":       bson.NewObjectID(),
		"orgId":     org.ID,
		"userId":    legacyUserID,
		"role":      "org.viewer",
		"createdAt": now,
	}); err != nil {
		t.Fatalf("insert legacy membership: %v", err)
	}
	legacy, err := membershipStore.ListByUser(ctx, legacyUserID, 10)
	if err != nil {
		t.Fatalf("list legacy membership: %v", err)
	}
	if got, want := len(legacy), 1; got != want {
		t.Fatalf("expected %d legacy membership, got %d", want, got)
	}
	if got, want := legacy[0].Roles[entities.FeatureExpense], entities.FeatureRoleViewer; got != want {
		t.Fatalf("expected legacy expense role %q, got %q", want, got)
	}
	if _, ok := legacy[0].Roles[entities.FeatureMember]; ok {
		t.Fatal("legacy org.viewer must not gain member access")
	}

	projectStore := mongodb.NewProjectStore(client)
	project, err := projectStore.Insert(ctx, entities.Project{
		OrgID:     org.ID,
		UserID:    user.ID,
		Name:      "Launch",
		Currency:  "USD",
		Tags:      []string{"food", "travel"},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("insert project: %v", err)
	}
	if got, want := project.Currency, "USD"; got != want {
		t.Fatalf("expected project currency %q, got %q", want, got)
	}
	if got, want := project.Tags, []string{"food", "travel"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("expected tags %v, got %v", want, got)
	}
	projectsList, err := projectStore.List(ctx, dao.ProjectFilter{
		OrgID: org.ID,
		Tags:  []string{"food", "other"},
		Limit: 20,
	})
	if err != nil {
		t.Fatalf("list projects: %v", err)
	}
	if got, want := len(projectsList), 1; got != want {
		t.Fatalf("expected %d project, got %d", want, got)
	}
	noProjects, err := projectStore.List(ctx, dao.ProjectFilter{
		OrgID: org.ID,
		Tags:  []string{"other"},
		Limit: 20,
	})
	if err != nil {
		t.Fatalf("list projects without matching tag: %v", err)
	}
	if got, want := len(noProjects), 0; got != want {
		t.Fatalf("expected %d project, got %d", want, got)
	}

	newTags := []string{"travel"}
	updatedProject, err := projectStore.Update(ctx, org.ID, project.ID, dao.ProjectUpdate{
		Tags:      &newTags,
		UpdatedAt: now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("update project tags: %v", err)
	}
	if got, want := updatedProject.Tags, []string{"travel"}; len(got) != 1 || got[0] != want[0] {
		t.Fatalf("expected tags %v, got %v", want, got)
	}

	secondProject, err := projectStore.Insert(ctx, entities.Project{
		OrgID:     org.ID,
		UserID:    user.ID,
		Name:      "Berlin",
		Currency:  "EUR",
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("insert second project: %v", err)
	}

	linkStore := mongodb.NewLinkStore(client)
	link, err := linkStore.Insert(ctx, entities.Link{
		OrgID:     org.ID,
		UserID:    user.ID,
		Slug:      "docs",
		URL:       "https://example.com/docs",
		Title:     "Docs",
		Tags:      []string{"docs", "team"},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("insert link: %v", err)
	}
	if link.ID == "" || link.Slug != "docs" {
		t.Fatalf("unexpected link: %+v", link)
	}

	if _, err := linkStore.Insert(ctx, entities.Link{
		OrgID:     org.ID,
		UserID:    user.ID,
		Slug:      "docs",
		URL:       "https://example.com/duplicate",
		CreatedAt: now,
		UpdatedAt: now,
	}); !errors.Is(err, entities.ErrSlugTaken) {
		t.Fatalf("expected ErrSlugTaken, got %v", err)
	}

	foundLink, err := linkStore.FindBySlug(ctx, "docs")
	if err != nil {
		t.Fatalf("find link by slug: %v", err)
	}
	if foundLink.ID != link.ID || foundLink.URL != "https://example.com/docs" {
		t.Fatalf("unexpected link: %+v", foundLink)
	}

	linkList, err := linkStore.List(ctx, dao.LinkFilter{
		OrgID: org.ID,
		Query: "do",
		Tags:  []string{"team"},
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("list links: %v", err)
	}
	if len(linkList) != 1 || linkList[0].ID != link.ID {
		t.Fatalf("expected one link, got %+v", linkList)
	}

	newURL := "https://example.com/new-docs"
	newTitle := "New docs"
	newLinkTags := []string{"docs"}
	disabled := true
	updatedLink, err := linkStore.Update(ctx, org.ID, link.ID, dao.LinkUpdate{
		URL:       &newURL,
		Title:     &newTitle,
		Tags:      &newLinkTags,
		Disabled:  &disabled,
		UpdatedAt: now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("update link: %v", err)
	}
	if updatedLink.URL != newURL || updatedLink.Title != newTitle || !updatedLink.Disabled() {
		t.Fatalf("unexpected updated link: %+v", updatedLink)
	}
	if _, err := linkStore.FindBySlug(ctx, "docs"); !errors.Is(err, entities.ErrLinkNotFound) {
		t.Fatalf("expected disabled link to be hidden, got %v", err)
	}
	if _, err := linkStore.FindByID(ctx, org.ID, link.ID); err != nil {
		t.Fatalf("expected management read of disabled link: %v", err)
	}

	enabled := false
	if _, err := linkStore.Update(ctx, org.ID, link.ID, dao.LinkUpdate{
		Disabled:  &enabled,
		UpdatedAt: now.Add(2 * time.Minute),
	}); err != nil {
		t.Fatalf("enable link: %v", err)
	}
	if _, err := linkStore.FindBySlug(ctx, "docs"); err != nil {
		t.Fatalf("expected enabled link to resolve: %v", err)
	}

	deletedLink, err := linkStore.Delete(ctx, org.ID, link.ID, now.Add(3*time.Minute))
	if err != nil {
		t.Fatalf("delete link: %v", err)
	}
	if deletedLink.Slug != "docs" {
		t.Fatalf("expected deleted link slug docs, got %+v", deletedLink)
	}
	if _, err := linkStore.FindBySlug(ctx, "docs"); !errors.Is(err, entities.ErrLinkNotFound) {
		t.Fatalf("expected deleted link to be hidden, got %v", err)
	}
	if _, err := linkStore.FindByID(ctx, org.ID, link.ID); !errors.Is(err, entities.ErrLinkNotFound) {
		t.Fatalf("expected deleted link to be unavailable, got %v", err)
	}
	if _, err := linkStore.Insert(ctx, entities.Link{
		OrgID:     org.ID,
		UserID:    user.ID,
		Slug:      "docs",
		URL:       "https://example.com/reused",
		CreatedAt: now,
		UpdatedAt: now,
	}); !errors.Is(err, entities.ErrSlugTaken) {
		t.Fatalf("expected deleted slug to stay reserved, got %v", err)
	}

	historicalLinks, err := linkStore.FindBySlugs(ctx, []string{"docs", "missing"})
	if err != nil {
		t.Fatalf("find deleted link by slug: %v", err)
	}
	if len(historicalLinks) != 1 || historicalLinks[0].ID != link.ID {
		t.Fatalf("expected deleted link for analytics, got %+v", historicalLinks)
	}

	analyticsStore := mongodb.NewLinkAnalyticsStore(client)
	hour := now.Truncate(time.Hour)
	if err := analyticsStore.UpsertHourly(ctx, []dao.LinkClickCount{
		{OrgID: org.ID, LinkID: link.ID, HourStart: hour, Count: 3},
		{OrgID: org.ID, LinkID: link.ID, HourStart: hour, Count: 2},
		{OrgID: org.ID, LinkID: link.ID, HourStart: hour.Add(time.Hour), Count: 4},
	}); err != nil {
		t.Fatalf("upsert link clicks: %v", err)
	}

	totals, err := analyticsStore.SumByLinks(ctx, dao.LinkStatsFilter{
		OrgID:   org.ID,
		LinkIDs: []string{link.ID},
		From:    hour,
		To:      hour.Add(2 * time.Hour),
	})
	if err != nil {
		t.Fatalf("sum link clicks: %v", err)
	}
	if len(totals) != 1 || totals[0].Clicks != 7 {
		t.Fatalf("expected 7 clicks, got %+v", totals)
	}

	state, acquired, err := analyticsStore.Acquire(ctx, 42, now, now.Add(time.Minute), hour)
	if err != nil {
		t.Fatalf("acquire analytics state: %v", err)
	}
	if !acquired || !state.LastCompletedHour.Equal(hour) {
		t.Fatalf("unexpected acquired state: %+v, acquired=%v", state, acquired)
	}
	if _, acquired, err := analyticsStore.Acquire(ctx, 42, now, now.Add(time.Minute), hour); err != nil {
		t.Fatalf("second acquire: %v", err)
	} else if acquired {
		t.Fatal("expected the active lease to block a second acquire")
	}
	if err := analyticsStore.Advance(ctx, 42, hour.Add(time.Hour)); err != nil {
		t.Fatalf("advance analytics state: %v", err)
	}
	if err := analyticsStore.Release(ctx, 42, now); err != nil {
		t.Fatalf("release analytics state: %v", err)
	}
	state, acquired, err = analyticsStore.Acquire(ctx, 42, now, now.Add(time.Minute), hour)
	if err != nil {
		t.Fatalf("reacquire analytics state: %v", err)
	}
	if !acquired || !state.LastCompletedHour.Equal(hour.Add(time.Hour)) {
		t.Fatalf("unexpected reacquired state: %+v, acquired=%v", state, acquired)
	}

	pixelStore := mongodb.NewAnalyticsStore(client)
	pixelSource, err := pixelStore.Insert(ctx, entities.AnalyticsSource{
		OrgID:       org.ID,
		Name:        "Homepage",
		Description: "Hero pixel",
		Key:         "testpixelkey1234",
		Events:      []string{"view", "click"},
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("insert analytics source: %v", err)
	}
	if _, err := pixelStore.Insert(ctx, entities.AnalyticsSource{
		OrgID:     org.ID,
		Name:      "Duplicate",
		Key:       "testpixelkey1234",
		Events:    []string{"view"},
		CreatedAt: now,
		UpdatedAt: now,
	}); !errors.Is(err, entities.ErrAnalyticsKeyTaken) {
		t.Fatalf("expected ErrAnalyticsKeyTaken, got %v", err)
	}
	foundSources, err := pixelStore.FindByKeys(ctx, []string{"testpixelkey1234"})
	if err != nil || len(foundSources) != 1 || foundSources[0].ID != pixelSource.ID {
		t.Fatalf("find analytics source by key: %+v, %v", foundSources, err)
	}
	if err := pixelStore.UpsertHourly(ctx, []dao.AnalyticsCaptureCount{
		{
			OrgID: org.ID, SourceID: pixelSource.ID, Event: "click", HourStart: hour,
			CountryCode: "IN", Device: "mobile", IsBot: false, ReferrerHost: "twitter.com", Count: 3,
		},
		{
			OrgID: org.ID, SourceID: pixelSource.ID, Event: "click", HourStart: hour,
			CountryCode: "IN", Device: "mobile", IsBot: false, ReferrerHost: "twitter.com", Count: 2,
		},
		{
			OrgID: org.ID, SourceID: pixelSource.ID, Event: "view", HourStart: hour.Add(time.Hour),
			CountryCode: "US", Device: "desktop", IsBot: true, ReferrerHost: "direct", Count: 4,
		},
	}); err != nil {
		t.Fatalf("upsert analytics captures: %v", err)
	}
	pixelStats, err := pixelStore.Stats(ctx, dao.AnalyticsCaptureFilter{
		OrgID:    org.ID,
		SourceID: pixelSource.ID,
		From:     hour,
		To:       hour.Add(2 * time.Hour),
		Interval: "hour",
	})
	if err != nil {
		t.Fatalf("analytics stats: %v", err)
	}
	if pixelStats.Total != 7 || len(pixelStats.Series) != 2 || len(pixelStats.Events) != 2 {
		t.Fatalf("unexpected analytics stats: %+v", pixelStats)
	}
	if pixelStats.Countries[0].Value != "US" || pixelStats.Countries[0].Count != 4 {
		t.Fatalf("unexpected analytics country breakdown: %+v", pixelStats.Countries)
	}
	pixelTotals, err := pixelStore.SumBySources(ctx, dao.AnalyticsBulkFilter{
		OrgID:     org.ID,
		SourceIDs: []string{pixelSource.ID},
		From:      hour,
		To:        hour.Add(2 * time.Hour),
	})
	if err != nil {
		t.Fatalf("sum analytics captures: %v", err)
	}
	if len(pixelTotals) != 1 || pixelTotals[0].Count != 7 {
		t.Fatalf("expected 7 captures, got %+v", pixelTotals)
	}

	expenseStore := mongodb.NewExpenseStore(client)
	expense, err := expenseStore.Insert(ctx, entities.Expense{
		OrgID:     org.ID,
		UserID:    user.ID,
		ProjectID: project.ID,
		Type:      entities.ExpenseTypeDebit,
		Amount:    1234,
		Currency:  "USD",
		Tags:      []string{"food"},
		SpentAt:   now,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("insert expense: %v", err)
	}
	if _, err := expenseStore.Insert(ctx, entities.Expense{
		OrgID:     org.ID,
		UserID:    user.ID,
		ProjectID: project.ID,
		Type:      entities.ExpenseTypeCredit,
		Amount:    5000,
		Currency:  "USD",
		Tags:      []string{"income"},
		SpentAt:   now,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("insert credit: %v", err)
	}
	if _, err := raw.Database(database).Collection("expenses").InsertOne(ctx, bson.M{
		"_id":         bson.NewObjectID(),
		"orgId":       org.ID,
		"userId":      user.ID,
		"projectId":   project.ID,
		"amount":      int64(700),
		"currency":    "USD",
		"description": "Legacy",
		"tags":        []string{"legacy"},
		"spentAt":     now,
		"createdAt":   now,
		"updatedAt":   now,
	}); err != nil {
		t.Fatalf("insert legacy expense: %v", err)
	}
	if _, err := expenseStore.Insert(ctx, entities.Expense{
		OrgID:     org.ID,
		UserID:    user.ID,
		ProjectID: secondProject.ID,
		Type:      entities.ExpenseTypeDebit,
		Amount:    500,
		Currency:  "EUR",
		SpentAt:   now,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("insert second project expense: %v", err)
	}

	expenseList, err := expenseStore.List(ctx, dao.ExpenseFilter{
		OrgID:      org.ID,
		ProjectIDs: []string{project.ID},
		Tags:       []string{"food"},
		Limit:      20,
	})
	if err != nil {
		t.Fatalf("list expenses: %v", err)
	}
	if got, want := len(expenseList), 1; got != want {
		t.Fatalf("expected %d expense, got %d", want, got)
	}
	if got, want := expenseList[0].Type, entities.ExpenseTypeDebit; got != want {
		t.Fatalf("expected type %q, got %q", want, got)
	}

	summary, err := expenseStore.SummarizeByProject(ctx, dao.ExpenseFilter{
		OrgID:      org.ID,
		ProjectIDs: []string{project.ID},
		Tags:       []string{"food"},
		Limit:      1,
	})
	if err != nil {
		t.Fatalf("summarize expenses: %v", err)
	}
	if got, want := len(summary), 1; got != want {
		t.Fatalf("expected %d summary group, got %d", want, got)
	}
	if got, want := summary[0].Count, int64(1); got != want {
		t.Fatalf("expected summary count %d, got %d", want, got)
	}
	if got, want := summary[0].DebitAmount, int64(1234); got != want {
		t.Fatalf("expected summary debit %d, got %d", want, got)
	}
	if got, want := summary[0].CreditAmount, int64(0); got != want {
		t.Fatalf("expected summary credit %d, got %d", want, got)
	}

	allSummary, err := expenseStore.SummarizeByProject(ctx, dao.ExpenseFilter{
		OrgID:      org.ID,
		ProjectIDs: []string{project.ID},
		Limit:      1,
	})
	if err != nil {
		t.Fatalf("summarize all expenses: %v", err)
	}
	if got, want := len(allSummary), 1; got != want {
		t.Fatalf("expected %d summary group, got %d", want, got)
	}
	if got, want := allSummary[0].Count, int64(3); got != want {
		t.Fatalf("expected all summary count %d, got %d", want, got)
	}
	if got, want := allSummary[0].DebitAmount, int64(1934); got != want {
		t.Fatalf("expected all summary debit %d, got %d", want, got)
	}
	if got, want := allSummary[0].CreditAmount, int64(5000); got != want {
		t.Fatalf("expected all summary credit %d, got %d", want, got)
	}

	orgSummary, err := expenseStore.SummarizeByProject(ctx, dao.ExpenseFilter{OrgID: org.ID})
	if err != nil {
		t.Fatalf("summarize org expenses: %v", err)
	}
	if got, want := len(orgSummary), 2; got != want {
		t.Fatalf("expected %d summary groups, got %d", want, got)
	}
	byCurrency := make(map[string]dao.ExpenseSummaryGroup, len(orgSummary))
	for _, group := range orgSummary {
		byCurrency[group.Currency] = group
	}
	if got, want := byCurrency["USD"].Count, int64(3); got != want {
		t.Fatalf("expected USD summary count %d, got %d", want, got)
	}
	if got, want := byCurrency["EUR"].DebitAmount, int64(500); got != want {
		t.Fatalf("expected EUR summary debit %d, got %d", want, got)
	}

	amount := int64(4321)
	expenseType := entities.ExpenseTypeCredit
	updated, err := expenseStore.Update(ctx, org.ID, expense.ID, dao.ExpenseUpdate{
		Type:      &expenseType,
		Amount:    &amount,
		UpdatedAt: now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("update expense: %v", err)
	}
	if got, want := updated.Amount, amount; got != want {
		t.Fatalf("expected amount %d, got %d", want, got)
	}
	if got, want := updated.Type, expenseType; got != want {
		t.Fatalf("expected type %q, got %q", want, got)
	}

	if err := expenseStore.Delete(ctx, org.ID, expense.ID); err != nil {
		t.Fatalf("delete expense: %v", err)
	}
	if _, err := expenseStore.FindByID(ctx, org.ID, expense.ID); !errors.Is(err, entities.ErrExpenseNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	mediaStore := mongodb.NewMediaStore(client)
	expiry := now.Add(time.Hour)
	pendingSize := int64(200)
	media, err := mediaStore.Insert(ctx, entities.Media{
		OrgID:           org.ID,
		UserID:          user.ID,
		Name:            "Launch",
		ObjectKey:       "media/" + org.ID + "/key",
		ContentType:     "video/mp4",
		Size:            100,
		Status:          entities.MediaStatusPending,
		ExpiresAt:       &expiry,
		UploadStartedAt: now,
		Tags:            []string{"mp4", "video"},
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	if err != nil {
		t.Fatalf("insert media: %v", err)
	}
	ready := entities.MediaStatusReady
	updatedMedia, err := mediaStore.Update(ctx, org.ID, media.ID, dao.MediaUpdate{
		Status:      &ready,
		Size:        &media.Size,
		ContentType: &media.ContentType,
		PendingSize: &pendingSize,
		UpdatedAt:   now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("update media: %v", err)
	}
	if got, want := updatedMedia.Status, entities.MediaStatusReady; got != want {
		t.Fatalf("expected status %q, got %q", want, got)
	}
	if got, want := updatedMedia.PendingSize, &pendingSize; got == nil || *got != *want {
		t.Fatalf("expected pending size %d, got %v", *want, got)
	}
	list, err := mediaStore.List(ctx, dao.MediaFilter{OrgID: org.ID, Tags: []string{"mp4"}, Limit: 10})
	if err != nil {
		t.Fatalf("list media: %v", err)
	}
	if len(list) != 1 || list[0].ID != media.ID {
		t.Fatalf("expected media %s, got %+v", media.ID, list)
	}
	if _, err := mediaStore.FindByID(ctx, "other-org", media.ID); !errors.Is(err, entities.ErrMediaNotFound) {
		t.Fatalf("expected org-scoped not found, got %v", err)
	}
	if _, err := mediaStore.SetDeleting(ctx, org.ID, media.ID, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("set media deleting: %v", err)
	}
	deleting, err := mediaStore.ListDeleting(ctx, 10)
	if err != nil {
		t.Fatalf("list deleting media: %v", err)
	}
	if len(deleting) != 1 || deleting[0].ID != media.ID {
		t.Fatalf("expected deleting media %s, got %+v", media.ID, deleting)
	}
	if err := mediaStore.Delete(ctx, media.ID); err != nil {
		t.Fatalf("delete media: %v", err)
	}
	if _, err := mediaStore.FindByID(ctx, org.ID, media.ID); !errors.Is(err, entities.ErrMediaNotFound) {
		t.Fatalf("expected deleted media to be hidden, got %v", err)
	}
}

func clearCollections(ctx context.Context, client *drivermongo.Client, database string) error {
	for _, collection := range integrationCollections {
		if _, err := client.Database(database).Collection(collection).DeleteMany(ctx, bson.D{}); err != nil {
			return err
		}
	}
	return nil
}
