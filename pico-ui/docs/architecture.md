# Architecture

## Overview

pico-ui is the browser client for the picoservice Go API. It is a React single
page application built with Vite. The current features are account signup,
login, email verification, an API console, organizations with a
context-sensitive Projects/Expenses/Links/Media/Analytics/Sharing workspace, project
debits and credits, organization short links, pixel analytics, and read-only
public shares.

```text
browser
  -> React signup / login / verification / organizations / projects / expenses / links / analytics / sharing pages
  -> TanStack Query hooks (cache, dedupe, invalidation)
  -> requestJSON (fetch, credentials: omit)
  -> VITE_API_BASE_URL (default http://localhost:8080) or the production API origin
  -> picoservice Lambda Function URL
  -> POST /users, POST /auth/login, POST /auth/logout, GET /auth/session,
     POST /auth/verify-email, GET/POST /orgs, GET/POST /projects,
     GET/POST/DELETE /expenses, GET /expenses/summary, share management routes,
     organization link management routes
  -> JSON response
  (public recipients open the API redirect at /s/{slug} directly)
```

The backend sends a verification email as part of `POST /users`. The email
contains a link and a 6-digit code. The link opens the UI at
`/verify-email#token=...`; the UI reads the fragment and calls the API. The UI
uses the link only for now; code verification is available through
`POST /auth/verify-email/otp`. After verification the user signs in at
`/login`, which returns an access token and a refresh token. `AuthProvider`
stores both in `localStorage` and restores the session from `/auth/session` on
load; `requestJSON` refreshes once on `401`.

## Structure

```text
src/
├── app/
│   ├── router.tsx                   # Route table
│   ├── workspace-layout.tsx         # RequireSession shell + AppShell
│   ├── query-client.ts              # TanStack Query client defaults
│   ├── query-keys.ts                # Shared query key factory
│   └── query-provider.tsx           # QueryClientProvider wiring
├── components/
│   ├── app-shell.tsx                # Sidebar shell for signed-in screens
│   ├── page-header.tsx              # Shared page title and actions
│   ├── brand.tsx                    # Shared Pico wordmark
│   ├── code-snippet.tsx             # Shared code + copy block
│   ├── copy-button.tsx              # Shared clipboard feedback button
│   ├── date-range-picker.tsx        # Preset/custom date range picker
│   ├── select-field.tsx             # Themed select with popover menu
│   ├── tag-input.tsx                # Shared badge-style tag entry
│   ├── theme-provider.tsx           # Existing light/dark/system provider
│   └── ui/                          # Generated shadcn primitives
├── features/
│   ├── api-docs/
│   │   ├── content.ts               # Curated endpoint reference data
│   │   ├── types.ts                 # Endpoint/section types
│   │   ├── components/              # Cards and endpoint navigation
│   │   └── pages/
│   │       └── api-docs-page.tsx
│   ├── auth/
│   │   ├── api.ts                   # Signup, login, logout, session, verification
│   │   ├── auth-provider.tsx        # Session context and protected-route guard
│   │   ├── error-message.ts         # Safe signup and login error mapping
│   │   ├── session.ts               # Session shape and invalid-session detection
│   │   ├── types.ts                 # SignUpInput, LoginInput, User, SessionResponse
│   │   ├── validation.ts            # Pure signup and login validation
│   │   ├── components/
│   │   │   ├── auth-shell.tsx
│   │   │   ├── login-form.tsx
│   │   │   ├── sign-up-form.tsx
│   │   │   └── sign-up-success.tsx
│   │   └── pages/
│   │       ├── login-page.tsx
│   │       ├── sign-up-page.tsx
│   │       └── verify-email-page.tsx
│   ├── design-system/
│   │   └── pages/
│   │       └── style-tile-page.tsx   # Public palette/type/pattern reference
│   ├── developer/
│   │   ├── api.ts                  # Ping and readiness checks
│   │   └── pages/
│   │       └── api-console-page.tsx
│   ├── expenses/
│   │   ├── api.ts                   # GET/POST/DELETE expenses
│   │   ├── error-message.ts         # Safe expense error mapping
│   │   ├── filters.ts               # Tag/date filter parsing
│   │   ├── money.ts                 # Decimal <-> minor units, formatting
│   │   ├── summary.ts               # Currency grouping for org totals
│   │   ├── types.ts                 # Expense, ExpenseType, ExpensePage, CreateExpenseInput
│   │   ├── validation.ts            # Pure expense validation
│   │   └── components/
│   │       ├── create-expense-form.tsx
│   │       ├── expense-filter-form.tsx
│   │       ├── expense-list.tsx
│   │       ├── expense-pagination.tsx
│   │       ├── expense-summary.tsx
│   │       └── org-expense-filter-form.tsx
│   ├── links/
│   │   ├── api.ts                   # Organization link management
│   │   ├── error-message.ts         # Safe link error mapping
│   │   ├── types.ts                 # ShortLink, LinkPage, filters, inputs
│   │   ├── validation.ts            # URL, alias, title, tag validation
│   │   ├── components/
│   │   │   ├── create-link-form.tsx
│   │   │   ├── edit-link-dialog.tsx
│   │   │   ├── link-filter-form.tsx
│   │   │   ├── link-list.tsx
│   │   │   └── qr-code-dialog.tsx
│   │   └── pages/
│   │       └── links-page.tsx
│   ├── media/
│   │   ├── api.ts                   # Media CRUD and upload lifecycle
│   │   ├── upload.ts                # Direct B2 PUT with progress
│   │   ├── error-message.ts         # Safe media and storage errors
│   │   ├── format.ts                # Bytes, dates, and media kind detection
│   │   ├── types.ts                 # Media, pages, upload targets, inputs
│   │   ├── validation.ts            # File, extension, tag, expiry validation
│   │   ├── components/
│   │   │   ├── delete-media-dialog.tsx
│   │   │   ├── edit-media-dialog.tsx
│   │   │   ├── media-card.tsx
│   │   │   ├── media-filter-form.tsx
│   │   │   ├── media-grid.tsx
│   │   │   ├── media-preview-dialog.tsx
│   │   │   ├── media-thumb.tsx
│   │   │   └── upload-media-dialog.tsx
│   │   └── pages/
│   │       └── media-page.tsx
│   ├── orgs/
│   │   ├── api.ts                   # GET/POST/PATCH orgs, GET org detail
│   │   ├── layouts/
│   │   │   └── org-workspace-layout.tsx
│   │   ├── error-message.ts         # Safe org error mapping
│   │   ├── types.ts                 # Org, CreateOrgInput
│   │   ├── validation.ts            # Pure org name/tag validation
│   │   ├── components/
│   │   │   ├── create-org-form.tsx
│   │   │   ├── edit-org-tags-dialog.tsx
│   │   │   ├── org-card.tsx
│   │   │   └── org-filter-form.tsx
│   │   └── pages/
│   │       ├── orgs-page.tsx
│   │       ├── org-projects-page.tsx
│   │       ├── org-expenses-page.tsx
│   │       └── project-detail-page.tsx
│   ├── sharing/
│   │   ├── api.ts                   # Create, list, status, and revoke shares
│   │   ├── error-message.ts         # Safe sharing error mapping
│   │   ├── permissions.ts           # Scope label mapping
│   │   ├── types.ts                 # Share credential and status shapes
│   │   ├── components/
│   │   │   ├── create-share-dialog.tsx
│   │   │   ├── share-dialog.tsx
│   │   │   └── public-share-badge.tsx
│   │   └── pages/
│   │       ├── sharing-page.tsx
│   │       └── shared-page.tsx      # Public read-only view
│   └── projects/
│       ├── api.ts                   # GET/POST/PATCH projects
│       ├── error-message.ts         # Safe project error mapping
│       ├── types.ts                 # Project, CreateProjectInput
│       ├── validation.ts            # Pure project name/tag validation
│       └── components/
│           ├── create-project-form.tsx
│           ├── edit-project-tags-dialog.tsx
│           ├── project-card.tsx
│           └── project-filter-form.tsx
├── hooks/                           # Shared hooks and page title
├── lib/
│   ├── api-client.ts                # JSON request wrapper and ApiError
│   ├── currencies.ts                # Supported currency codes
│   ├── date-range.ts                # Date range presets and labels
│   ├── env.ts                       # Public API base URL
│   ├── tags.ts                      # Shared tag normalization/validation
│   └── text.ts                      # Byte-length helper
├── test/
│   └── setup.ts                     # Testing Library setup
├── App.tsx                          # Renders the router
└── main.tsx                         # Providers and BrowserRouter
```

## Signup flow

1. Unauthenticated users land on `/login`; `/signup` is linked from there.
2. `SignUpPage` renders the form.
3. `validateSignUp` checks required fields, email shape, and byte limits.
4. `signUp` posts `{name,email,password}` to `/users`.
5. A `201` response switches the page to the success state with the entered
   email.
6. Errors stay on the form and are shown through an accessible alert.

The form is disabled while the request is in flight. The success state offers a
"Use a different email" action that returns to an empty form.

## Login flow

1. `LoginPage` renders the email and password form.
2. `validateLogin` checks the email shape and required password.
3. `AuthProvider.login` posts `{email,password}` to `/auth/login`.
4. The backend returns an access token and a refresh token; the UI stores both
   in `localStorage`, keeps the user in memory, and navigates to `/orgs`.
5. `401` maps to "Email or password is incorrect." and `403` maps to "Verify your
   email before signing in."
6. On reload, `AuthProvider` reads the stored tokens and calls
   `GET /auth/session` to restore the user. A `401` refreshes once; a failed
   refresh clears the tokens and
   protected routes redirect to `/login`.

`requestJSON` sends the token as `Authorization: Bearer`. Signing out clears the
stored token and calls `/auth/logout`.

## Email verification flow

1. The backend sends a link to `{PUBLIC_BASE_URL}/verify-email#token=...`.
2. The UI reads `token` from the URL fragment.
3. `VerifyEmailPage` calls `POST /auth/verify-email` with `{"token":"..."}`.
4. On success, the page shows a "Continue to sign in" action.
5. The page shows loading, verified, expired/invalid, missing-token, or network
   states.
6. Network failures offer a retry action; the backend verification is
   idempotent.

The fragment is not sent to the static host or its access logs. The token is
sent to the API only in the POST body. Verification does not create a session;
the user signs in afterwards.

The same email also contains a 6-digit code valid for 10 minutes with at most 5
attempts. The UI does not render an OTP form yet; clients can call
`POST /auth/verify-email/otp` with `{"email":"...","code":"..."}`. Resend
rotates the code and returns `Retry-After: 60` plus `retryAfterSeconds: 60`.

## Authenticated workspace

Protected routes render inside `RequireSession`, which shows a loading state
while `/auth/session` resolves and redirects to `/login` when there is no
session.

- `/` redirects to `/orgs` when authenticated, otherwise `/login`.
- `GET /orgs?tags=...&limit=100` loads the organization list.
- `POST /orgs` creates an organization and its owner membership.
- `PATCH /orgs/{orgID}?orgId=...` updates the owner's organization name or tags.
- A `401` triggers one refresh attempt; when refreshing also fails, it clears
  the session and redirects to `/login`.
- New organizations are prepended when no tag filter is active; otherwise the
  filtered list reloads.
- The workspace sidebar shows the signed-in email and offers sign out.

The actor is the access-token `sub`; the UI never sends a `userId` query
parameter. Org-scoped requests send `?orgId=`, which must match the
organization used to render the screen.

## Landing and API console

`/` redirects signed-in users to `/orgs`, the landing page. Organizations are
created from a dialog on `/orgs`, not an inline form. Entering an organization
switches the sidebar to Projects, Expenses, Links, Media, Analytics, and Sharing.

`/api` is the signed-in API console. It shows the configured `VITE_API_BASE_URL`,
checks `GET /ping` and `GET /ready`, and provides copyable curl examples. It does
not manage API keys or show usage analytics yet.

## Workspace shell

`WorkspaceLayout` combines `RequireSession` with `AppShell`, so global signed-in
pages do not render the shell themselves. `AppShell` provides the sidebar,
mobile sheet, navigation state, and the signed-in user footer. The global
sidebar contains Organizations, API console, and a new-tab link to the public
API docs. `/` redirects to `/orgs`.

`OrgWorkspaceLayout` wraps `/orgs/:orgId`. It loads the organization once,
replaces the sidebar with Projects, Expenses, Links, Media, Analytics, and
Sharing, and provides the organization, roles, and permission flags through
`Outlet` context.
It renders its own `AppShell`; organization pages are not nested inside
`WorkspaceLayout`. Links, Media, Analytics, and Sharing are hidden without the
corresponding feature role. Child pages do not fetch the organization again.

`PageHeader` provides the shared eyebrow, title, description, and action layout.
Auth screens use `AuthShell` with a split brand panel, while `/api-docs` keeps
its public header so it works without a session.

## Organization expenses

`/orgs/:orgId` redirects to `/orgs/:orgId/projects`. The organization-wide
Expenses page at `/orgs/:orgId/expenses` lists expenses across every project.

- Project filter, all-match tag filter, and inclusive date range.
- 20-item pagination using `GET /expenses`.
- Currency-grouped net, credit, and debit totals from
  `GET /expenses/summary`; amounts are never added across currencies.
- Each row shows its project name.
- Creating an expense stays on the project page because the project owns the
  currency. Deleting is available from the organization ledger.
- The legacy `/orgs/:orgId/dashboard` route redirects to this page.

## Sharing

`/orgs/:orgId/sharing` lists organization share credentials from
`GET /orgs/{orgID}/credentials?kind=share`.

- The list is intentionally compact: name, resource, access summary, status,
  and expiry. Permissions, creator, and dates live in a details sheet.
- Status tabs filter All/Active/Expired/Revoked with counts; search and resource
  filters run client-side over the fetched page.
- Existing URLs cannot be recovered because only the token hash is stored.
  The details sheet offers "Create replacement" for org and project shares.
- Last-used is not displayed because share requests do not update it.
- `share.admin` or the owner can revoke; `share.viewer` is read-only.
- Expense shares are deferred until a project/expense picker exists.

## Organization links

`/orgs/:orgId/links` is the organization short-link manager. It is protected by
`RequireSession`; the page hides the New link and edit/delete actions when the
token lacks the matching `link.*` role.

- The page loads `GET /orgs/{orgID}/links` with `q`, `tags`, `limit`, and
  `offset`. Search is an alias prefix; tags use any-match semantics. The search
  input is debounced by 300ms and applying either filter resets the page to
  offset 0.
- The response is `{items,nextOffset}`. Pagination uses Previous/Next because
  there is no total count endpoint.
- Create uses `POST /orgs/{orgID}/links`; the form mirrors the server rules for
  `http`/`https` URLs, 3–32 character lowercase aliases, a 120-byte title, and
  the shared 20-tag/32-byte tag limits.
- Edit uses `PATCH` for the destination, title, tags, and disabled state. The
  alias is immutable; it is displayed read-only in the edit dialog.
- Disable/enable is reversible. Delete is a tombstone and the confirmation says
  the alias cannot be reused. Deleted links disappear from the list.
- The copy action and QR dialog use `shortUrl` from the API, not a URL built
  from the UI origin. The redirect itself is public at the configured
  short-link origin (`https://link.uppixl.com` in deployment).
- Query keys derive from the user ID, organization ID, filters, and offset.
  Mutations invalidate the organization's link root.

## Organization analytics

`/orgs/:orgId/analytics` lists named analytics pixels, and
`/orgs/:orgId/analytics/:sourceId` is the capture dashboard.

- The list loads `GET /orgs/{orgID}/analytics/sources` with a debounced name
  prefix and `nextOffset` pagination. It fetches 30-day capture totals for the
  visible page in one `GET /orgs/{orgID}/analytics/stats` request and renders
  missing sources as zero.
- Create uses `POST /orgs/{orgID}/analytics/sources` with a name, optional
  description, and an allowlisted event list. Events are lowercased,
  deduplicated, limited to 20, and validated with the same pattern as the
  server.
- The detail page loads the source and its stats. The pixel URL and path come
  from the API; the UI never builds the public pixel origin itself.
- Filters are an inclusive local date range, event, grouping (`day`/`hour`),
  device, country, referrer host, and bot status. Applying or resetting filters
  updates the TanStack Query key and refetches.
- KPI cards show total, human, and bot captures plus the top event, country, and
  device. The Recharts area chart shows captures over time. Breakdown cards show
  countries, devices, traffic, and referrers, with the top six values per
  dimension.
- `analytics.viewer` can read; `analytics.editor` can create; only
  `analytics.admin` can delete. Owners use the wildcard. New captures appear
  after the next CDN log-ingestion run, not immediately.

## Organization media

`/orgs/:orgId/media` is a card grid of organization files. Media is managed by
`media.viewer`, `media.editor`, and `media.admin`; owners use the wildcard.
Media is public to anyone with its URL.

- Cards show an image thumbnail when the content type is an image, a video
  preview for video files, and a type tile for audio, HTML, code, PDF, and other
  files. Pending records show an upload-pending state.
- Tag filters use any-match semantics. The extension is expected to be a tag;
  clicking a tag on a card toggles the filter.
- The upload dialog selects one file, derives its extension, collects a name,
  tags, and permanent/temporary expiry, creates the record, PUTs the file
  directly to B2 with `XMLHttpRequest` progress, and calls complete.
- If creation succeeds but the upload fails, the dialog keeps the pending record
  and retries that record instead of creating a duplicate. Canceling a new
  upload best-effort deletes the pending record.
- Replace and retry use the same dialog. Replace keeps the old file live until
  complete. If the file type changes, the UI updates the extension tag after
  complete.
- Preview renders images, video, and audio inline. HTML, JavaScript, PDF, and
  other files open in a new tab on the media origin; they are never iframed in
  the app origin.
- Delete warns that all object versions and the public URL are removed.
- The page uses 20-item pagination and reloads after create, replace, edit, and
  delete.

## Organization and project workspace

`/orgs/:orgId/projects` is the project list tab.
`/orgs/:orgId/projects/:projectId` is the project expense page.

- Projects are listed in the Projects tab. The New project action opens a dialog
  containing the create form.
- Organization cards show their tags. Clicking a tag toggles it in the compact
  “Filter tags (any)” toolbar and reloads the organization list from the server.
- Organization tag filtering uses any-match semantics: selecting team and
  finance returns organizations with either tag. This matches project tag
  filtering and differs from expense tag filtering, which requires every tag.
- Owners can edit organization tags from the card. The list reloads after an
  edit because the organization may no longer match the active filter.
- Creating an organization while a filter is active reloads the filtered list;
  without a filter, the new organization is prepended.
- The filtered empty state is “No organizations match these tags.”
- The organization sidebar context shows the organization's name, tags, owner
  badge, and share action. It provides Projects, Expenses, Links, Media, Analytics,
  and Sharing.
- The Projects page shows project names, currencies, and tags, with no expense
  information.
- Each project has a currency selected at creation; it is shown next to the
  project name.
- Project tags can be edited from the project card. The list reloads after an
  edit because the project may no longer match the active filter.
- Clicking a project name or arrow opens its expense page.
- The project page consumes the organization from the workspace context and
  loads the project and its debits and credits.
- If the project list is paginated, request its summary with `projectIds` from the
  current page and merge rows by `projectId`, zero-filling projects without
  matching expenses. Never map projects to summary rows by array position.
- The project identity (eyebrow, name, organization, tags) and the New expense
  action sit in a compact toolbar above the net hero. On large screens the net
  hero spans the full width, the filter toolbar follows, and the ledger fills the
  remaining viewport height: only the expense list scrolls, so the net total and
  filters stay visible. On smaller screens the page uses normal document
  scrolling.
- The net summary is the page's largest type. It uses the container-relative
  `text-metric-fluid` size so the amount can grow to fill the full-width hero
  without overflowing, and a single formula line shows the credit minus debit
  values that produce it. An ink chip labels the figure, and the accent rule is
  moss for a positive net and vermilion for a negative one.
- The create form exists only inside a modal and is not rendered until the New
  expense button is pressed.
- Each expense is a debit (money out) or credit (money in). Amounts are always
  positive; the type supplies the direction. The create form defaults to debit
  and sends the selected type.
- Expenses inherit the project currency; the expense form has no currency field.
- Creating or deleting an expense reloads the current filter and page so the
  summary stays correct. A successful create closes the modal.
- If there are no projects, the organization page prompts for one.
- If a project has no expenses, its page shows an empty state.
- If filters match nothing, the list shows a filtered empty state and the
  summary shows zero.

### Project tags and filtering

- Project tags are created in the project form and edited in a modal from the
  project card.
- Tags use the shared badge input. Comma or Enter commits a draft, blur commits
  a pending draft, duplicates are ignored, and badges are removable.
- The project filter is a compact toolbar labeled “Filter tags (any)” with a tag
  input and Clear. It has no Apply button because tags apply immediately.
- Adding or removing a filter tag, or clicking a tag badge on a project card,
  reloads the project list from the server.
- Project tag filtering uses **any-match** semantics: selecting food and travel
  returns projects with food, travel, or both. This intentionally differs from
  expense tag filtering, which requires every tag.
- Filtered empty state: “No projects match these tags.”
- Clearing the filter reloads the unfiltered project list.

### Expense filters, totals, and pagination

- Filter controls render as a compact toolbar. The tag field is labeled “Filter
  tags (all)”; it shares a row with one date range picker, Apply, and Clear on
  desktop. The toolbar stacks into compact rows on mobile and has no card
  heading or helper copy.
- Tags use a badge input shared by the filter toolbar and the create form.
  Typing a comma or pressing Enter commits the draft into a removable badge;
  blur also commits a pending draft. Every filter badge must match.
- Duplicate tags are ignored, and Backspace on an empty draft removes the last
  badge.
- The date picker is a single button that opens presets (Today, Last 7 days,
  Last 30 days, This month, Last month) and a custom start/end calendar. Presets
  include today; “This month” ends today rather than at month end.
- The selected dates are inclusive local calendar dates. The client converts
  the from date to the start of day and the to date to the end of day, then sends
  RFC 3339 timestamps to the API.
- The client rejects an inverted range before making a request; the backend
  validates it again.
- `totalCount`, `totalDebit`, `totalCredit`, and `netTotal` come from
  `GET /expenses/summary` and describe every expense matching the filters. They
  are never derived from the current page. `netTotal` is
  `totalCredit - totalDebit`.
- The list shows 20 expenses per page. `GET /expenses` returns `items` and
  `nextOffset`; Previous and Next change only `offset`. Changing pages does not
  refetch the summary.
- Applying filters resets `offset` to zero. Clear resets tags and dates and
  reloads the first page and summary.
- Totals are in minor units and are formatted with the project currency. The
  list rows show a debit or credit badge and a signed amount; the large animated
  total shows the net, with credit and debit figures beside it.

### Money conversion

Expense amounts are stored by the backend as integer minor units. The form
accepts a decimal amount and converts it using the project currency exponent:

```text
12.99 USD -> 1299
100 JPY   -> 100
1.234 KWD -> 1234
```

The conversion uses string parsing, not floating point. Display uses
`Intl.NumberFormat`. Amounts remain positive after conversion; debit/credit is a
separate type, and net totals subtract debits from credits.

## API documentation page

`/api-docs` is public and does not require a session. The page is a
curated guide rather than generated Swagger output.

- Content lives in typed data in `src/features/api-docs/content.ts`.
- Sections cover health, authentication, users, email verification,
  organizations, memberships, projects, expenses, and common error behavior.
- Each endpoint shows its method, path, access level, parameters, request/response
  examples, errors, and important notes.
- Search filters endpoints by method, path, title, section, parameters, errors,
  and notes. It hides empty sections and shows a filtered empty state.
- Copy buttons use `navigator.clipboard` for paths, request bodies, and response
  examples.
- The layout uses a sticky desktop sidebar and a collapsible mobile section
  navigator.
- The page links back to `/orgs` when authenticated, otherwise `/login`.
- The app header and auth shell link to the guide.

The backend README and architecture document remain the canonical API contract.
When an endpoint, request shape, response shape, or rule changes, update
`src/features/api-docs/content.ts` in the same change.

## API contract

### `POST /auth/login`

Request:

```json
{
  "email": "ada@example.com",
  "password": "correct horse"
}
```

Success: `200` with
`{"accessToken":"...","tokenType":"Bearer","user":{...},"expiresAt":"..."}`.
Invalid credentials return `401`; unverified accounts return `403`.

### `POST /auth/logout`

Success: `204`. Clears the cookie fallback; the UI also clears the stored token.
Tokens are stateless, so an already issued token remains valid until it expires.

### `GET /auth/session`

Success: `200` with `{"user":{...},"expiresAt":"..."}` when
`Authorization: Bearer` or the cookie is valid. Missing, invalid, or expired
credentials return `401`.

### `POST /users`

Request:

```json
{
  "name": "Ada Lovelace",
  "email": "ada@example.com",
  "password": "correct horse"
}
```

Success: `201` with a user object containing `id`, `name`, `email`,
`emailVerified`, `createdAt`, and `updatedAt`.

The backend validates and normalizes the input again. Client validation only
improves feedback; it is not a security boundary.

### `POST /auth/verify-email`

Request:

```json
{
  "token": "..."
}
```

Success: `200` with `{"status":"verified","userId":"...","email":"..."}`.
Invalid, expired, or mismatched tokens return `400` with a generic message.

### `POST /auth/verify-email/otp`

Request:

```json
{
  "email": "ada@example.com",
  "code": "123456"
}
```

Success: `200` with `{"status":"verified","userId":"...","email":"..."}`.
Invalid or expired codes return `400`; too many failed attempts also return
`400` with a distinct message.

### `POST /auth/verify-email/resend`

Request:

```json
{
  "email": "ada@example.com"
}
```

Success: `202` with `{"status":"sent","retryAfterSeconds":60}` and the
`Retry-After: 60` header. The response is generic for unknown or verified
addresses and each resend rotates the code.

### `GET /orgs?tags=food,travel&limit=100`

Success: `200` with
`{"items":[{"id","name","userId","tags","createdAt","updatedAt"}]}`. Only
organizations where the user has a membership are returned. `tags` uses
any-match semantics: an organization is returned when it has at least one of the
requested tags. Absent or empty tags returns all organizations. Organizations
without a stored tags field read as an empty list.

### `POST /orgs`

Request:

```json
{
  "name": "Acme Inc.",
  "tags": ["team", "finance"]
}
```

Success: `201` with the created organization. The backend also creates the
owner membership. Names are required and capped at 120 bytes. Tags are optional,
trimmed, deduplicated, sorted, and capped at 20 items of 32 bytes each.

### `GET /orgs/{orgID}?orgId=...`

Success: `200` with the organization, including `tags`. The token must carry a
role for the organization. The path ID is canonical; `?orgId=` must match it and
`RequireOrgAccess` checks the route permission against the role.

### `PATCH /orgs/{orgID}?orgId=...`

Request with either or both fields:

```json
{
  "name": "Acme Labs",
  "tags": ["team", "finance"]
}
```

Success: `200` with the updated organization. At least one field is required.
Only the owner may update. `tags: []` clears all organization tags.

### `GET /orgs/{orgID}/media?orgId=...&tags=...&limit=20&offset=0`

Returns one page of media as `{items,nextOffset}`. Tags use any-match semantics.
The list includes pending records; `url` is empty until complete.

### `POST /orgs/{orgID}/media?orgId=...`

Creates `{name,contentType,size,tags,expiresAt?}` and returns `{media,upload}`.
`upload.headers` are the signed B2 headers; `upload.expiresAt` is checked before
retrying.

### `POST /orgs/{orgID}/media/{mediaID}/upload?orgId=...`

Starts a retry or replacement from `{contentType,size}` and returns
`{media,upload}`. The current file stays live until complete.

`POST /orgs/{orgID}/media/{mediaID}/complete?orgId=...` has no body. The UI calls
it after the direct PUT; a `409` or `502` leaves the dialog open with a retry
action.

`PATCH /orgs/{orgID}/media/{mediaID}?orgId=...` updates `name`, `tags`, and
`expiresAt`; `null` clears the expiry. `DELETE` removes the media and its public
URL. The upload body never passes through `requestJSON`; use
`src/features/media/upload.ts`, which adds no bearer token and strips
`content-length` and `host` from the signed headers.

### `GET /orgs/{orgID}/links?orgId=...&q=...&tags=...&limit=20&offset=0`

Returns one page of organization short links as `{items,nextOffset}`. `q` is an
alias prefix; `tags` uses any-match semantics. Disabled links are included.
Deleted links are excluded. `shortUrl` is an absolute URL on the configured
short-link origin.

### `POST /orgs/{orgID}/links?orgId=...`

Creates a short link from `{url,slug?,title?,tags?}`. An omitted alias is
generated. The response is `201` with the link record.

### `PATCH /orgs/{orgID}/links/{linkID}?orgId=...`

Updates `url`, `title`, `tags`, and/or `disabled`. The alias is immutable.
`DELETE` tombstones the link, and `GET /s/{slug}` is the public `302` redirect;
neither is called through `requestJSON` from the UI.

### `GET /orgs/{orgID}/analytics/links?orgId=...&ids=...`

Returns `{items:[{linkId,clicks}]}` for up to 100 links. `from` and `to` are
optional RFC 3339 bounds; the server defaults to the last 30 days. The Links
page fetches this once for the visible page and renders missing links as zero.
The endpoint requires `links.stats`, which all link roles have.

### Analytics sources

- `POST /orgs/{orgID}/analytics/sources?orgId=...` creates
  `{name,description?,events}` and returns `201`. Events are allowlisted,
  lowercased, deduplicated, and limited to 20.
- `GET /orgs/{orgID}/analytics/sources?orgId=...&q=...&limit=20&offset=0`
  returns `{items,nextOffset}`. `q` matches the start of the name.
- `GET`, `PATCH`, and `DELETE /orgs/{orgID}/analytics/sources/{sourceID}`
  read, update, or delete one source. `PATCH` accepts `name`, `description`,
  `events`, and `disabled`. Deleting keeps historical counters.
- `GET /orgs/{orgID}/analytics/sources/{sourceID}/stats?orgId=...` accepts
  `from`, `to`, `interval=hour|day`, `event`, `country`, `device`, `bot`, and
  `referrer`, and returns `{total,series,events,breakdowns}`. Breakdowns contain
  `countries`, `devices`, `bots`, and `referrers` arrays of `{value,count}`.
  The default range is 30 days; the maximum is 365 days. The series contains
  only buckets with captures.
- `GET /orgs/{orgID}/analytics/stats?orgId=...&ids=...` returns
  `{items:[{sourceId,captures}]}` for up to 100 sources. The Analytics list uses
  this once per visible page and renders missing sources as zero.
- `GET /p/{key}?event=...` is public and returns a 1x1 GIF. The UI never calls it
  through `requestJSON`; users embed `pixelUrl` from the API. Missing `event`
  defaults to `view`, and non-allowlisted events are ignored during ingestion.
  The pixel is uncached and counts include bots unless filtered with
  `bot=false`.

Source keys, event names, and counts are server-owned. The UI displays
`pixelUrl`/`pixelPath` as returned and never builds the pixel origin itself.

### `GET /projects?orgId=...&tags=food,travel&limit=100`

Success: `200` with `{"items":[...]}`. Projects belong to the organization.
`tags` uses any-match semantics: a project is returned when it has at least one
of the requested tags. Absent or empty tags returns all projects.

### `GET /projects/{projectID}?orgId=...`

Success: `200` with the project. The user must be a member of the organization.

### `POST /projects?orgId=...`

Request:

```json
{
  "name": "General",
  "currency": "USD",
  "tags": ["travel", "food"]
}
```

Success: `201` with the created project. Names are required and capped at 120
bytes. Currency is a three-letter ISO code and is immutable after creation.
Tags are trimmed, deduplicated, sorted, and capped at 20 items of 32 bytes each.

### `PATCH /projects/{projectID}?orgId=...`

Request with either or both fields:

```json
{
  "name": "Renamed",
  "tags": ["new"]
}
```

Success: `200` with the updated project. At least one field is required.
`tags: []` clears all project tags.

### `GET /expenses?orgId=...&projectId=...&projectIds=...&tags=...&from=...&to=...&limit=20&offset=0`

Success: `200` with:

```json
{
  "items": [],
  "nextOffset": 20
}
```

Expenses are scoped to the organization. `projectId` limits them to one project;
`projectIds` limits them to up to 100 comma-separated projects. Do not send both.
`tags=food,travel` requires every tag to match. `tag` remains available as a
single-tag fallback. `from` and `to` are inclusive RFC 3339 bounds. `limit` and
`offset` paginate `items` only. `nextOffset` is `null` on the last page.

### `GET /expenses/summary?orgId=...&projectId=...&projectIds=...&tags=...&from=...&to=...`

Success: `200` with totals grouped by project and currency:

```json
{
  "items": [
    {
      "projectId": "...",
      "currency": "USD",
      "totalCount": 42,
      "totalDebit": 100000,
      "totalCredit": 123456,
      "netTotal": 23456
    }
  ]
}
```

The summary accepts the same filters as the list and has no pagination.
`netTotal` is `totalCredit - totalDebit`. Amounts are never added across
currencies.

### `POST /expenses?orgId=...`

Request:

```json
{
  "projectId": "...",
  "type": "debit",
  "amount": 1299,
  "description": "Lunch",
  "tags": ["food"],
  "spentAt": "2026-01-02T12:30:00Z"
}
```

`type` is `debit` for money out or `credit` for money in. It defaults to debit
when omitted. `amount` is a positive integer in minor units; `type` carries the
direction. The project must belong to the organization. Currency is inherited
from the project. Records without a type are read and aggregated as debit.

### `PATCH /expenses/{expenseID}?orgId=...`

Request with any subset of `projectId`, `type`, `amount`, `description`, `tags`,
and `spentAt`. At least one field is required. `type`, when supplied, must be
`debit` or `credit`. Currency is inherited from the project and cannot be
changed.

### `DELETE /expenses/{expenseID}?orgId=...`

Success: `204`.

## Error mapping

| Condition         | UI message                                                       |
| ----------------- | ---------------------------------------------------------------- |
| `400`             | The server's validation message                                  |
| `409`             | An account with this email already exists.                       |
| `502`             | We couldn't send the verification email. Please try again.       |
| Network failure   | Could not reach the server. Check your connection and try again. |
| Other `4xx`/`5xx` | Something went wrong. Please try again.                          |

Internal server details are never displayed.

Verification errors use their own page states:

- `400` — invalid or expired link
- missing fragment token — incomplete link
- network or unexpected failure — retry action
- success — verified message

Organization errors:

- `400` — server validation message
- `403` — permission message
- `401` — expired or invalid session; after one refresh attempt, clear it and redirect to login
- `403` — the token lacks the role or route permission
- `404` — a resource was removed or the account no longer exists
- network or other failures — retry or generic message

## Configuration

| Variable                | Scope      | Purpose                                     |
| ----------------------- | ---------- | ------------------------------------------- |
| `VITE_API_BASE_URL`     | build time | API origin, default `http://localhost:8080` |
| `VITE_API_PROXY_TARGET` | dev server | Optional proxy target; unused by default    |

- The browser calls the API directly and sends `Authorization: Bearer`. The Go
  API allows `PUBLIC_BASE_URL` through `middleware.CORS`.
- `VITE_*` values are public and are embedded in the bundle.
- Copy `.env.example` to `.env.local` for local overrides. `.env` files are
  ignored; `.env.example` is committed.

## Routing

`src/app/router.tsx` is the single route table:

- `/signup` — signup page
- `/login` — sign-in page
- `/verify-email` — reads the fragment token and verifies it
- `/api-docs` — public, searchable API reference
- `/design` — public design-system style tile
- `/` — redirects to `/orgs`
- `/api` — signed-in API console
- `/orgs` — organization list and creation
- `/orgs/:orgId` — redirects to `/orgs/:orgId/projects`
- `/orgs/:orgId/projects` — project list for an organization
- `/orgs/:orgId/projects/:projectId` — project expenses
- `/orgs/:orgId/expenses` — organization-wide expenses
- `/orgs/:orgId/links` — organization short links
- `/orgs/:orgId/media` — organization media library
- `/orgs/:orgId/analytics` — organization analytics sources
- `/orgs/:orgId/analytics/:sourceId` — pixel capture dashboard
- `/orgs/:orgId/sharing` — share links and permissions
- `/orgs/:orgId/dashboard` — redirects to organization expenses
- `/shared` — public read-only view opened by a share link
- `*` — redirects through `/`

Protected routes render inside `RequireSession`.

`BrowserRouter` lives in `main.tsx` so tests can use `MemoryRouter`. A static
host must serve `index.html` for unknown paths.

## Decisions

### Vite, React, and TypeScript

The existing scaffold already provides this stack. It keeps the app small and
fast without a server framework.

### shadcn/ui and Tailwind

The repository already contains shadcn primitives and theme tokens. Reusing them
keeps the auth page consistent with future screens and avoids a second design
system.

### Editorial Brutalist visual system

The interface uses warm paper surfaces, ink borders, vermilion primary actions,
moss credit values, and acid-lime navigation. Bricolage Grotesque carries
display headings and money figures; Inter carries UI and body text. The custom
`text-display`, `text-title`, `text-metric`, `text-metric-fluid`,
`text-heading`, and `text-label` utilities in `src/index.css` define the scale,
so hierarchy is applied through tokens rather than one-off font sizes.
`text-metric-fluid` is container-relative and is used for the project ledger net
so it scales to its column. `/design` is the public living style tile for the
palette, type scale, and core patterns.

### React Router now

A router is included because signup, login, and verification are separate
screens. Route registration stays in one file.

### Plain React state instead of a form library

The signup form has three fields and one request. A pure validation function and
local state are enough. Add a form library only when multiple forms repeat the
same behavior.

### TanStack Query for server data

Feature `api.ts` modules still own `requestJSON` and the wire contract.
TanStack Query owns fetching, caching, and invalidation. Query keys live in
`src/app/query-keys.ts`; the client and provider live in `src/app`. Org and
project records are cached by ID, and project pages seed their project-detail
cache from the project list. Expense list and summary queries are keyed by
project plus filters, so pagination reuses the page cache and does not refetch
the summary. Mutations invalidate the affected query roots instead of manually
reloading effects. UI-only state remains local React state.

### Strong generated-code lint exception

`src/components/ui/**` and `src/hooks/use-mobile.ts` are shadcn-generated and
disable `react-hooks/set-state-in-effect`. Application code keeps the strict
rule.

### Tokens in localStorage

Login posts credentials to `/auth/login`, which returns a 30-minute access JWT
and a 30-day refresh token. `AuthProvider` stores both in `localStorage` and
`requestJSON` sends the access token as `Authorization: Bearer`. On a `401`,
`requestJSON` calls `/auth/refresh` once, stores the rotated pair, and retries
the original request. The backend also sets HttpOnly cookie fallbacks, but the
UI does not rely on them. This survives refresh and works across origins without
third-party cookie restrictions. The tradeoff is that XSS can read both tokens,
and stateless tokens cannot be revoked before they expire.

### Project-owned currency

Currency belongs to the project, not to each expense. The project form selects
it at creation, the project list and project page display it, and the expense
form converts decimal input using that currency. The backend copies the project
currency into each expense when it is created.

### Debit/credit direction on expenses

An expense amount is always positive. A `type` field records whether the money
left (`debit`) or arrived (`credit`), so direction is not encoded in the sign of
a minor-unit amount. Project totals are sums of both directions:
`netTotal = totalCredit - totalDebit`. Legacy records without a type are treated
as debit on read and in Mongo aggregation, so no migration is required. The UI
shows a badge and signed amount per row and keeps the large net total with a
credit/debit breakdown.

### Project and organization tags filter on the server

Project and organization filtering is server-side so results are not limited by
whichever records happened to be loaded by a previous request. Both use
any-match semantics while expense tags use all-match semantics: projects and
organizations are containers with several organizing labels, whereas expense
tags usually narrow a spending view. The UI sends selected tags as `tags=...`
and reloads only the affected list. Organization tags are owner-editable from
the card; the organization list is assembled from membership IDs, so filtering
applies within the fetched membership page.

### Shared tag input and validation

Tag entry is identical across organizations, projects, and expenses, so the
badge input lives in `src/components/tag-input.tsx` and normalization limits live
in `src/lib/tags.ts`. This avoids a feature importing another feature's internals
and keeps the backend's 20-tag/32-byte contract in one UI module.

### Date range presets on the existing calendar

The expense date filter uses one picker built from the installed
`react-day-picker` calendar and popover instead of two native date inputs or a
new date-range dependency. Presets are pure helpers in `src/lib/date-range.ts`
so their inclusive boundaries are unit tested. The picker writes the same
`yyyy-MM-dd` form values as before, which keeps the RFC 3339 conversion and the
backend contract unchanged.

### Themed select menus instead of native popups

Native `<select>` popups are rendered by the operating system and ignore the
paper-and-ink tokens, which is especially visible in dark mode. All dropdowns
use `src/components/select-field.tsx`, a small wrapper over the Base UI select
primitives. It keeps the trigger aligned with `Input`, opens a themed popover
below the field, and shows the selected option with a check mark. Use it instead
of adding native selects.

### Curated API guide instead of Swagger

The API is small enough that a hand-curated guide is clearer than generated
Swagger output. It can explain identity caveats, membership scenarios, tag
semantics, and money conversion in plain language. Content is typed and kept in
one data module, while the backend documents remain the canonical contract. The
tradeoff is that contract changes must update both places; the docs rule records
that obligation.

### Separate page and summary reads

`GET /expenses` returns one page and `nextOffset`; it never runs an aggregate.
`GET /expenses/summary` computes totals over the filtered set, grouped by project
and currency. The UI never sums the current page, so paging does not change the
displayed total and filters are the single source of truth. A page request stays
bounded by its limit, and all project summaries arrive in one request instead of
one request per project.

### Currency-grouped expense totals

An organization can hold projects in different currencies, and minor units are
not comparable across them. The Expenses page loads one grouped summary and sums
within each currency before displaying it. A single organization-wide expense
total would be numerically wrong for mixed-currency organizations.

### Viewport-contained project ledger

On desktop the project expense page is a fixed-height workspace: the project
identity and New expense action form a compact toolbar, the net hero spans the
full width, filters stay in place, and the expense list scrolls inside the
remaining space. This makes the net total the dominant figure while keeping it
visible during a long ledger scan. The net uses a container-relative type size so
it can grow into the full-width hero without overflowing, and the layout falls
back to normal page scrolling below `lg` or when the fixed content cannot fit.

### Expense creation in a modal

The project page keeps the expense list visible and exposes creation through a
single New expense button. The form lives in a dialog so the page is not
dominated by an empty form, and because creation is occasional rather than the
primary reading task. The form defaults to debit and can record a credit. The
dialog has a title, description, and Cancel action; successful creation closes
it and refreshes the current page and totals.

## Known debt

- Tokens are stateless and cannot be revoked before they expire; signing out
  clears the stored tokens only. Both tokens are in `localStorage`, so XSS can
  read them.
- Refresh rotation returns a new token but does not invalidate the old one.
- No resend UI; an expired link has no recovery path in the UI yet.
- No OTP input in the UI yet; code verification is API-only.
- No organization settings or membership screens.
- The editorial visual system currently covers the shell, page headers, org
  list/detail, filter toolbars, and the project ledger. Auth, dialogs, and API
  docs still use the older component-level styling.
- No standalone project screens beyond the project expense page.
- Project tag editing is available, but project rename/delete is not in the UI.
- No expense edit; list/create/delete only.
- No debit/credit filter in the expense toolbar; both directions are shown
  together.
- Server-side project tag filtering still uses a 100-project page with no
  pagination UI.
- Server-side organization tag filtering applies within the 100-membership page
  because the list is assembled from membership IDs. A merged membership/org
  query would be needed at larger counts.
- Date filters use the browser's local timezone; there is no timezone selector.
- TanStack Query caches server data for 30 seconds by default; a stale project can
  briefly appear until a mutation invalidates its query or the cache expires.
- The organization list still uses effect-based fetching. Migrate it to TanStack
  Query; the org/project pages are already on it.
- No deployment configuration or static-host SPA rewrite.
- `VITE_API_BASE_URL` is fixed at build time, so each environment needs its own
  build.
- No end-to-end or visual regression tests.

## Extending the UI

1. Add a feature folder with types, API, validation, components, and pages.
2. Keep API calls in the feature's `api.ts`.
3. Register routes in `src/app/router.tsx`.
4. Add colocated Vitest + Testing Library tests.
5. Update this document, `docs/engineering-standards.md`, and `README.md` when the
   contract or setup changes.
