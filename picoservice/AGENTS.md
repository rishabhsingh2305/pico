# picoservice agent instructions

## Project snapshot

- Go 1.27, chi v5, an AWS Lambda API behind a public Function URL, plus
  scheduled analytics and media cleanup Lambdas. All use the same binary;
  `APP_MODE=analytics` and `APP_MODE=media-cleanup` select the jobs.
- No API Gateway. CORS is handled by the shared `middleware.CORS` layer in the
  chi router; the Function URL has no CORS configuration.
- MongoDB Atlas via the official `go.mongodb.org/mongo-driver/v2` driver.
- MongoDB-backed APIs for users, organizations, memberships, projects,
  expenses, short links, media, and named analytics pixels.
- Projects own a currency; expenses inherit it at creation. Projects also carry
  up to 20 tags (32 bytes each) and can be filtered by any matching tag.
- Organizations carry up to 20 tags (32 bytes each), filter with any-match
  semantics, and allow owner tag edits. Organization tag filtering applies within
  the 100-membership list page.
- Expenses are debits (money out) or credits (money in). Amounts stay positive;
  `type` carries direction. Missing types are read and aggregated as debit.
- Expense lists support `projectId`, `projectIds` (up to 100), all-match `tags`
  (legacy single `tag`), inclusive `from`/`to`, and pagination. List responses
  contain one page and `nextOffset`; they do not compute totals.
  `GET /expenses/summary` accepts the same filters and returns totals grouped by
  project and currency over the full filtered set. `netTotal` is
  `totalCredit - totalDebit`, and amounts are never added across currencies.
- Short links are organization-scoped records in `links`. Management uses the
  `link` feature (`link.viewer`/`link.editor`/`link.admin`); `GET /s/{slug}` is
  public, returns a `302` redirect with
  `Cache-Control: public, max-age=0, s-maxage=600`. Browsers revalidate
  immediately; Bunny caches for 10 minutes and the exact URL
  is purged after mutations. Aliases are globally unique and immutable; delete is a
  tombstone that keeps the alias reserved. The redirect is resolved without
  organization context.
- `SHORT_BASE_URL` builds public `shortUrl` values. `BUNNY_API_KEY` enables
  best-effort purging of the exact redirect URL after create/update/delete and
  is required for media. The edge cache TTL (10 minutes) lives in Bunny, not
  application config. Purge failures are logged, never returned to clients.
- Media bytes live in a private Backblaze B2 bucket accessed through its S3 API
  and served publicly by Bunny with S3 origin authentication. Management uses
  the `media` feature (`media.viewer`/`media.editor`/`media.admin`). The API
  stores metadata and issues a presigned PUT; complete HEADs the object and
  verifies size and modification time. Object keys are random and stable across
  replacement, so the public URL does not change. `expiresAt` absent means
  permanent. `MediaCleanupFunction` runs every 15 minutes, deletes expired
  ready media, abandoned pending uploads older than 24 hours, and failed
  deletions; it deletes every B2 version and purges the exact Bunny URL before
  hard-deleting the record. Media tags are lowercase, non-empty, include the
  file extension by convention, and filter with any-match semantics.
- Link click and pixel capture analytics come from Bunny Logging API v2, not
  from request-path writes. `AnalyticsFunction` runs on
  `cron(0/15 * * * ? *)` (UTC `:00`/`:15`/`:30`/`:45`), processes one hour at a
  time, writes `link_clicks_hourly` and `analytics_captures_hourly`, and stores
  its watermark/lease in `link_analytics_state`. It only handles the configured
  short-link host, `/s/` and `/p/` paths, counts `2xx`/`3xx`, deduplicates by
  Bunny `requestId`, and upserts with `$max`. `GET
  /orgs/{orgID}/analytics/links` returns link totals; empty hours advance the
  watermark without rows. `BUNNY_PULL_ZONE_ID` enables the job.
- Analytics sources are organization records with an allowlisted event list.
  Management uses the `analytics` feature
  (`analytics.viewer`/`analytics.editor`/`analytics.admin`). `GET /p/{key}`
  is public, always returns a 1x1 GIF, and never reads MongoDB.
  `Cache-Control: no-store, max-age=0` keeps every pixel request loggable.
  Missing `?event=` defaults to `view`; non-allowlisted events are ignored
  during ingestion. Stats are counts only: total, series, events, countries,
  devices, bot flag, and referrer host. Raw logs, unique visitors, funnels, and
  custom properties are not exposed.
- pico-ui serves a public `/api-docs` guide mirroring this API contract. Keep
  API changes reflected in `../pico-ui/src/features/api-docs/content.ts`.
- Health API: `GET /ping` returns `200 {"message":"pong"}`; `HEAD /ping`
  returns an empty `200`. `GET /ready` pings MongoDB and returns
  `200 {"status":"ok"}` or `503 {"error":"database unavailable"}`.
- Org-scoped routes require `?orgId=` plus at least one feature role for that
  organization in the access token, or a share credential for read-only share
  access. The actor comes from `Authorization: Bearer`
  (or the `pico_auth` cookie fallback). Path-scoped org and member routes repeat
  `orgId` in the query and must match the path. Authorization is in-memory:
  route permission from `internal/authz/resources/routes.yml`, feature-role
  permissions from `features.yml`. Tokens carry strings such as
  `"expense.editor"`; a user can have different roles per feature. No membership
  database lookup runs per request. Share links use `Authorization: Share
  <opaque-token>`, resolve through the `credentials` collection, and carry
  route scopes plus a resource scope. Share responses are read-only and omit
  `userId`.
- Protected routes authenticate with a stateless HS256 access JWT (30 minutes)
  and a stateless refresh token (30 days). `/auth/refresh` re-queries
  memberships and reissues both tokens. Login returns both tokens in the
  response body and sets HttpOnly cookie fallbacks. The UI stores tokens in
  `localStorage`. Login requires a verified email. `?userId=` is never accepted
  as identity.
- Passwords are bcrypt-hashed and never returned. No user or org delete endpoints.
- Signup creates an unverified user and emails a signed JWT verification link
  plus a 6-digit code. The link opens the UI, which calls
  `POST /auth/verify-email`; the code is verified with
  `POST /auth/verify-email/otp`. Codes expire after 10 minutes with at most 5
  attempts. Resend rotates both and is throttled and generic.
- `JWT_SECRET`, `PUBLIC_BASE_URL`, `EMAIL_FROM`, `SMTP_ADDR`,
  `MEDIA_S3_ENDPOINT`, `MEDIA_S3_REGION`, `MEDIA_S3_BUCKET`,
  `MEDIA_S3_KEY_ID`, `MEDIA_S3_APPLICATION_KEY`, `MEDIA_CDN_BASE_URL`, and
  `BUNNY_API_KEY` are required. `PUBLIC_BASE_URL` is the UI origin and the
  default CORS origin. `CORS_ALLOWED_ORIGINS` optionally overrides the CORS
  origin list. `SMTP_USERNAME` and `SMTP_PASSWORD` are optional and set
  together. `SHORT_BASE_URL` is optional; when set it requires
  `BUNNY_API_KEY`. `BUNNY_PULL_ZONE_ID` enables the link and pixel analytics
  job.
- Build with SAM (`template.yaml`); run locally with `make run`.
- `MONGODB_URI` and `MONGODB_DATABASE` are required.
- Local settings live in `.env` (ignored); `sample.env` is committed.
  `APP_ENV=dev` selects `dev.env` and `dev.deploy.env`; `APP_ENV=prod` selects
  `prod.env` and `prod.deploy.env`; no `APP_ENV` uses `.env` and `deploy.env`.
  Make targets for `run`, `indexes`, `test-integration`, and `invoke` load the
  selected app env; `deploy` stays explicit.
- Unique indexes are created with `make indexes`, not during Lambda startup.

## Read first

- `docs/architecture.md` — request flow, package boundaries, data model, API, decisions, known debt.
- `docs/engineering-standards.md` — clean code, DRY, modularity, testing, and verification rules.

## Commands

| Command | Purpose |
| --- | --- |
| `make run` | Run the local HTTP server on `:8080` (loads the selected app env) |
| `make analytics` | Run one link and pixel analytics ingestion pass or a `--from`/`--to` backfill (loads the selected app env) |
| `make media-cleanup` | Run one media expiry and cleanup pass (loads the selected app env) |
| `make test` | Run Go tests only (integration tests skip) |
| `make test-integration` | Run MongoDB integration tests (loads the selected app env; requires `MONGODB_TEST_URI`) |
| `make check` | Check formatting, run `go vet`, and run tests |
| `make indexes` | Create MongoDB indexes (loads the selected app env; requires `MONGODB_URI` and `MONGODB_DATABASE`) |
| `make build` | Run `sam build` |
| `make invoke` | Invoke the Lambda locally with `events/function-url.json` (Docker and the selected app env required) |
| `make deploy` | Deploy the SAM stack (explicit env; does not load an app env file) |
| `make ship` | Deploy through `scripts/deploy.sh` using the selected app and deploy env files |
| `make url` | Print the deployed Function URL |
| `sam validate --lint` | Validate template changes |

## Non-negotiable rules

- **Boundaries:** Lambda/AWS event types belong only in `internal/lambdahttp`. MongoDB driver types belong only in `internal/dao/mongodb` in production code; integration tests may use the driver to isolate and drop test databases. S3/AWS SDK types belong only in `internal/storage`; services consume the `services.MediaObjectStore` interface. Transport middleware belongs only in `internal/middleware`. SMTP and message construction belong only in `internal/email`; services consume the `services.Mailer` interface. Bunny purge HTTP belongs only in `internal/cdn`; controllers consume the `controllers.LinkPurger` interface and services consume `services.MediaCachePurger`. Bunny logging HTTP belongs only in `internal/analytics/bunny`; `internal/analytics` stays pure. Controllers must not import `events`, `lambda`, AWS SDKs, `internal/dao`, `internal/storage`, or the MongoDB driver.
- **Dependency direction:** `main`/`cmd` → `internal/app` → `routes`/`services`/`dao/mongodb`/`email`/`storage`; `routes` → `controllers`, `middleware`, `httpx`, `authz`; `controllers` → `services`, `middleware`, `entities`, `httpx`, `validation`; `services` → `dao`, `entities`, `validation`, stdlib, JWT; `dao` → `entities`; `dao/mongodb` → `dao`, `entities`, MongoDB driver; `storage` → AWS SDK, stdlib; `email` → stdlib; `middleware` → `httpx`, `authz`, chi; `authz` → `entities`, stdlib, and YAML parsing; `lambdahttp` → `httpx`; `entities`, `httpx`, and `validation` import stdlib only. Controllers depend on small consumer-side service interfaces.
- **Thin controllers:** controllers parse/validate HTTP input and write responses. Business logic lives in services. DTOs and response mapping stay in `internal/controllers`; do not query MongoDB from controllers.
- **Tenancy:** org-scoped routes must use `middleware.RequireOrgAccess` after `middleware.Authenticate`; user-scoped routes that need an actor use only `middleware.RequireAuth`. The actor is the JWT `sub`; the tenant is `?orgId=`; the route permission comes from `routes.yml`; feature roles come from the token `orgs` map and `features.yml`. The owner is implicit: token issuance writes `["*"]` when `orgs.userId` matches the actor, and `"*"` is never stored in `features.yml` or a membership record. Feature-management permissions are enforced by middleware; services only protect the owner account (the owner cannot be added, removed, or have roles changed). Never describe query parameters as authentication.
- **Passwords:** hash with bcrypt; never store plaintext, log passwords, or return hashes. Password changes verify the current password. Email verification tokens are not access tokens and must never authorize API calls.
- **JSON contract:** all responses are JSON. Use the shared helpers in `internal/httpx` and the error shape `{"error":"..."}`. HEAD responses carry no body. `204` responses have no body.
- **DRY:** keep constants, response helpers, route registration, validation, and config in one place. The domain subrouters in `internal/routes` are the source for registration, middleware, and each path's `Allow` header; `router.go` mounts them under their prefixes. Apply the rule of three; do not abstract prematurely.
- **CORS:** use the shared `middleware.CORS` layer wired in `routes.New`.
  `CORS_ALLOWED_ORIGINS` defaults to `PUBLIC_BASE_URL`; `*` reflects any
  non-null origin and is development-only. Do not also configure Function URL
  CORS; duplicate `Access-Control-*` headers break browsers.
- **Architecture:** do not add API Gateway, replace chi, add an ODM/generic repository, or add a Lambda proxy/framework library without explicit approval.
- **State:** no global mutable state, no `init()`, no hidden I/O. Wire dependencies in `internal/app`; create one MongoDB client per process and never per request.
- **Configuration:** `BUNNY_API_KEY` is required for media and short-link purging. `SHORT_BASE_URL` is optional; when set it enables custom short URLs. `BUNNY_PULL_ZONE_ID` is optional and enables the scheduled link and pixel analytics job; it requires `BUNNY_API_KEY` and `SHORT_BASE_URL`. `MEDIA_S3_ENDPOINT`, `MEDIA_S3_REGION`, `MEDIA_S3_BUCKET`, `MEDIA_S3_KEY_ID`, `MEDIA_S3_APPLICATION_KEY`, and `MEDIA_CDN_BASE_URL` are required. They are application settings and belong in the app env file, never a deploy env file. Application values belong in `.env` or `$(APP_ENV).env` (ignored), with `sample.env` as the committed template. `APP_ENV=dev` selects `dev.env` and `dev.deploy.env`; `APP_ENV=prod` selects `prod.env` and `prod.deploy.env`; unset uses `.env` and `deploy.env`. `make run`, `analytics`, `media-cleanup`, `indexes`, `test-integration`, and `invoke` load the selected app env; `make deploy` must not. AWS deployment settings belong in `deploy.env` or `$(APP_ENV).deploy.env` (ignored), with `sample.deploy.env` and per-environment samples committed; `make ship`/`scripts/deploy.sh` load the selected files. Do not put application secrets in a deploy env file.
- **Database:** every call takes a `context.Context` with a timeout; log driver errors with `request_id` and never return them to clients. DAO contracts live in `internal/dao`; implementations live in `internal/dao/mongodb`. Add indexes in `internal/dao/mongodb/indexes.go`.
- **Query efficiency:** list handlers return one page and must not run unbounded aggregates. Aggregates live on separate summary endpoints, grouped server-side; clients must not issue one totals request per item. Every list query pattern needs an index matching its filters and sort. Verify new or changed patterns with `explain("executionStats")`; do not use `$facet` to combine a page with an unbounded summary.
- **Errors:** wrap with `%w`, log once at the boundary, never silently ignore. No `log.Fatal`/`os.Exit` outside `main`.
- **Logging:** use `log/slog`; never log secrets, tokens, connection strings, passwords, or full request bodies.
- **Dependencies:** stdlib, chi, `aws-lambda-go`, `mongo-driver/v2`, `golang.org/x/crypto` (bcrypt), `github.com/golang-jwt/jwt/v5` (access and refresh tokens), `gopkg.in/yaml.v3` (authorization policy), and the AWS SDK v2 S3 client (`internal/storage` only) are approved. Justify new dependencies and verify they are maintained.
- **Tests:** every behavior change and bug fix needs a test. Tests live under `test/` and use only exported APIs. Prefer table-driven tests and `httptest`. Integration tests must skip unless `MONGODB_TEST_URI` is set.
- **Docs:** update `README.md`, `docs/architecture.md`, `docs/engineering-standards.md`, and `AGENTS.md` when the API or architecture changes.
- **Known debt:** if you touch an area listed in `docs/architecture.md` under Known debt, fix it or explain why not.

## Clean code and modularity

These are standing rules for all changes, not feature-specific advice.

- **Single responsibility:** every package, type, and function should have one
  reason to change. Split orchestration, parsing, I/O, persistence, and HTTP
  mapping instead of growing one service.
- **Thin entrypoints:** `main`, `cmd`, and Lambda handlers only wire dependencies
  and delegate. Business rules stay in `internal/services`; request/response
  mapping stays in controllers.
- **Narrow interfaces:** services depend on small consumer-side interfaces. Do
  not widen a DAO or service interface because a caller happens to need one more
  method. Add a focused interface instead.
- **Honest names:** names should describe the responsibility. Prefer
  `LinkHourProcessor`, `LinkStatsReader`, and `hourStart` over vague
  `AnalyticsHelper`, `Service`, or `bucketStart`.
- **No speculative abstraction:** keep schemas and services domain-specific.
  Introduce a generic abstraction only when a second real use case exists.
- **Explicit side effects:** inject clocks and external clients. Keep parsing,
  filtering, and counting pure where possible. Do not hide I/O behind
  convenience helpers.
- **Idempotent writes:** recompute aggregates and upsert with `$max` or `$set`
  as appropriate. A retry or partial failure must not double-count or lower a
  counter.
- **Explicit failure handling:** handle empty input, retries, cancellation, and
  partial failures deliberately. Empty results are not errors; transport,
  authentication, and storage failures are.
- **No hidden state:** no global mutable state, no `init()` side effects, no I/O
  at import time. Wire dependencies in `internal/app`.
- **Background jobs:** deploy them separately from request handlers. Process a
  bounded unit at a time, acquire a lease, save progress after each successful
  unit, and never advance progress after a failed or partial run.
- **Tests at the right layer:** pure helpers get unit tests, HTTP clients get
  `httptest` tests, services get fakes, MongoDB behavior gets integration tests,
  and every route change gets a route-policy test.
- **Docs follow contracts:** update `README.md`, `docs/architecture.md`, and this
  file whenever a contract, boundary, or operational behavior changes.

## Adding a route

1. Add or extend the domain record in `internal/entities`.
2. Add request/response DTOs and the controller method in
   `internal/controllers`.
3. Add the service input and business logic in `internal/services`; keep the
   controller thin.
4. Add or extend the DAO contract in `internal/dao` and its MongoDB
   implementation in `internal/dao/mongodb`.
5. Put email delivery behind `services.Mailer` and implement message/SMTP work
   in `internal/email`.
6. Add behavior tests in `test/controllers`, `test/services`, and
   `test/dao/mongodb` using `httptest` or integration fixtures as appropriate.
7. Register the route in the matching domain subrouter in `internal/routes`
   (`routes_users.go`, `routes_orgs.go`, and so on), including
   `middleware.RequireAuth` or `middleware.RequireOrgAccess` where appropriate.
   The per-route 405 `Allow` header is derived automatically.
8. Add the route to `internal/authz/resources/routes.yml` and, for org routes,
   grant its unit permission to the feature roles or share scopes. `test/routes` walks
   the router and fails when a route and the policy drift.
9. Update the route contract in `README.md` and `docs/architecture.md`, and the
   public guide in `../pico-ui/src/features/api-docs/content.ts`.
10. Add indexes in `internal/dao/mongodb/indexes.go` if the route introduces a
    new query pattern or uniqueness constraint.
11. Decide whether the route is a page read or an aggregate. Page reads return
    one page and `nextOffset`; aggregates use a separate summary endpoint.
    Verify the query plan with `explain("executionStats")`.
12. Run `make check`; run `sam validate --lint` if the template changed.

## Definition of done

- [ ] Tests added or updated
- [ ] `MONGODB_TEST_URI` integration tests pass when MongoDB behavior changed and credentials are available
- [ ] `make indexes` updated/documented if indexes changed
- [ ] `make check` passes
- [ ] Every route has an `internal/authz/resources/routes.yml` entry, and every feature-role permission matches an org-scope route
- [ ] `explain("executionStats")` checked for new or changed query patterns
- [ ] `sam validate --lint` passes if `template.yaml` changed
- [ ] Docs updated if the API or architecture changed
- [ ] No `.aws-sam/` artifacts, secrets, or unrelated formatting changes
