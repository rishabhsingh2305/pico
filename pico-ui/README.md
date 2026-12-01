# pico-ui

The browser client for picoservice. Built with React 19, TypeScript, Vite,
Tailwind CSS 4, shadcn/ui, React Router, and TanStack Query.

Current scope: signup, login, email verification, an API console, organization
list/create, a context-sensitive organization workspace, project expenses,
organization-wide expenses, short links, media uploads and management, pixel
analytics, share-link management, and read-only public share pages.
Organizations carry tags and can be filtered by any matching tag. Entering an
organization changes the sidebar to Projects, Expenses, Links, Media, Analytics,
and Sharing. The
Expenses page lists every expense across the organization with project, tag, and
date filters plus currency-grouped totals. Projects carry tags and can be
filtered by any matching tag. Opening a project shows its debits and credits,
with tag/date filters, a server-computed net total, and 20-item pagination.
Organizations are created in a modal from the Organizations page.

The Media page is a card grid backed by presigned Backblaze B2 uploads. It
supports image thumbnails, type tiles for other files, tag filtering, upload and
replace dialogs with progress, preview, metadata editing, and delete. HTML and
script files open on the media origin in a new tab; they are never iframed in
the app. Media is public to anyone with its URL.

The UI uses an editorial “paper and ink” design system: warm parchment surfaces,
vermilion and moss data accents, acid-lime navigation, Bricolage Grotesque
display type, and Inter for UI text. Open `http://localhost:5173/design` for the
living style tile with the palette, type scale, and core patterns.

## Requirements

- Node.js 22+
- Corepack and pnpm 12
- The picoservice backend running locally on `:8080`

## Setup

```bash
corepack enable
corepack pnpm install
cp .env.example .env.local
```

The default `.env.example` points the UI directly at the Go API at
`http://localhost:8080`. The API allows `http://localhost:5173` through CORS and
accepts the UI origin, so bearer requests work without a proxy.

## Commands

| Command                      | Purpose                               |
| ---------------------------- | ------------------------------------- |
| `corepack pnpm dev`          | Start Vite at `http://localhost:5173` |
| `corepack pnpm test`         | Run Vitest once                       |
| `corepack pnpm test:watch`   | Run Vitest in watch mode              |
| `corepack pnpm typecheck`    | Type-check the app                    |
| `corepack pnpm lint`         | Run ESLint                            |
| `corepack pnpm format`       | Format with Prettier                  |
| `corepack pnpm format:check` | Verify formatting                     |
| `corepack pnpm build`        | Type-check and build to `dist/`       |
| `corepack pnpm preview`      | Preview the production build          |

## Local development

Start the backend:

```bash
cd ../picoservice
cp sample.env .env   # first time only
# Edit .env. PUBLIC_BASE_URL must be http://localhost:5173 for the UI link.
make run
```

Start the UI in another terminal:

```bash
corepack pnpm dev
```

Open `http://localhost:5173`. Signup posts directly to `POST /users`. The
backend sends a verification email containing a link and a 6-digit code.
Clicking the link opens `/verify-email#token=...` in the UI, which calls the
verification API. The UI currently uses the link; code verification is available
through `POST /auth/verify-email/otp`. After
verification, sign in at `/login`; the backend returns an access token and a
refresh token, which the UI stores in `localStorage`. Requests send the access
token as `Authorization: Bearer`; a `401` refreshes the pair once and retries.
The UI restores the session from `/auth/session` on reload. Then
continue to `/orgs` to create and list organizations. Organizations accept tags
at creation, show them on their cards,
and can be filtered with a tag toolbar; owners can edit tags from the card. Open
an organization to see its context-sensitive sidebar. Projects have editable
tags and can be filtered server-side by any matching tag. The Expenses page
shows every expense across the organization with project, tag, and date filters
and currency-grouped totals. Open a project to manage its expenses. The project
page records each entry as a debit (money out) or credit (money in),
filters by comma-separated tags (all must match) and a date range picker with
presets or custom start/end dates, shows the filtered net total with credit and
debit breakdowns, and paginates the expense list without changing that total. On
desktop the ledger fills the viewport and only the expense list scrolls, keeping
the net total visible.

Open `http://localhost:5173/api-docs` for the public, in-app API reference. It
includes searchable endpoint cards, request/response examples, and copy buttons.

Owners and members with a `link.*` role can manage organization short links at
`/orgs/:orgId/links`. A link can use a custom alias or a generated one, carries
optional tags, and can be edited, disabled, re-enabled, deleted, copied, opened,
or shown as a QR code. The table shows a 30-day click count fetched in one bulk
request for the visible page; links without data render as zero. The redirect
itself is public at the short-link origin under `/s/{slug}`; only management
requires an account.

Owners and members with an `analytics.*` role can create named pixels at
`/orgs/:orgId/analytics`. Each source has an allowlisted event list and a public
pixel URL on the short-link origin. Embed the pixel with `?event=view` or fire
other allowlisted events from JavaScript. The detail dashboard shows total,
human, and bot captures, an hourly or daily Recharts time series, and
country/device/traffic/referrer breakdowns, filtered by date range, event,
device, country, referrer, and bot status. Counts are read from Bunny CDN logs
and appear after the next ingestion run; the list shows 30-day captures in one
bulk request.

Owners and members with `share.*` roles can manage share links from the
organization's Sharing page. Generated URLs are shown once at creation; the
page uses a compact list with status tabs and a details panel for resources,
scopes/permissions, status, expiry, and creator. It supports creating
replacement links and revoking links. Share links expire after 7, 30, or 365 days,
are read-only, and can also be created from the quick share buttons. A link opens
`/shared` with an opaque token in the URL fragment (`#share=...`). The page reads
the token, stores it in `sessionStorage`, removes it from the URL, and sends it
as `Authorization: Share` on the existing read routes. Public badges appear only
for users who can manage shares.

## Configuration

| Variable                | Scope      | Description                                 |
| ----------------------- | ---------- | ------------------------------------------- |
| `VITE_API_BASE_URL`     | build time | API origin, default `http://localhost:8080` |
| `VITE_API_PROXY_TARGET` | dev server | Optional proxy target; unused by default    |

`VITE_*` values are public and embedded in the browser bundle. Never put
secrets in this project. The browser calls the API directly and sends the access
token in the `Authorization` header. The API allows the UI origin through CORS.

## Routes

| Path                               | Screen                      |
| ---------------------------------- | --------------------------- |
| `/signup`                          | Signup page                 |
| `/login`                           | Sign-in page                |
| `/verify-email`                    | Email verification          |
| `/`                                | Redirects to `/orgs`        |
| `/api`                             | API console                 |
| `/api-docs`                        | Public API documentation    |
| `/design`                          | Public design-system tile   |
| `/orgs`                            | Organization list + create  |
| `/orgs/:orgId`                     | Redirects to Projects       |
| `/orgs/:orgId/projects`            | Project list + create       |
| `/orgs/:orgId/projects/:projectId` | Project expenses            |
| `/orgs/:orgId/expenses`            | Organization-wide expenses  |
| `/orgs/:orgId/links`               | Organization short links    |
| `/orgs/:orgId/analytics`           | Pixel analytics sources     |
| `/orgs/:orgId/analytics/:sourceId` | Pixel analytics dashboard   |
| `/orgs/:orgId/sharing`             | Share links and permissions |
| `/orgs/:orgId/dashboard`           | Redirects to Expenses       |
| `/shared`                          | Public read-only share view |
| `*`                                | Redirect through `/`        |

## API integration

- `src/features/api-docs/content.ts` is the curated in-app API reference shown
  at `/api-docs`. It documents every backend endpoint, identity rules, examples,
  errors, pagination, and tag-filter semantics.
- `src/lib/api-client.ts` parses JSON and throws `ApiError` with the HTTP
  status.
- `src/features/auth/api.ts` calls `POST /users`,
  `POST /auth/verify-email`, and `POST /auth/verify-email/otp`.
- `src/features/orgs/api.ts` calls `GET/POST /orgs`, `GET /orgs/{id}`, and
  `PATCH /orgs/{id}` for owner tag edits. `GET /orgs` sends `tags` for
  any-match filtering. Organization creation includes tags. Tags are normalized
  with the shared 20-tag/32-byte limits.
- `src/features/developer/api.ts` checks `GET /ping` and `GET /ready` for the
  API console. Both are public endpoints.
- `src/features/links/api.ts` calls the organization link management routes and
  paginates with `nextOffset`. The page treats `shortUrl` from the API as
  authoritative.
- `src/features/analytics/api.ts` calls analytics source CRUD, the per-source
  stats endpoint, and the bulk stats endpoint. Query keys derive from the
  organization, source, date range, interval, and dimension filters.
- `src/features/projects/api.ts` calls `GET/POST /projects`,
  `GET /projects/{id}`, and `PATCH /projects/{id}` for tag edits. Project
  creation includes the currency and tags. The project list sends `tags` to the
  server, where any matching tag includes the project.
- `src/features/expenses/api.ts` calls `GET/POST /expenses`,
  `GET /expenses/summary`, and `DELETE /expenses/{id}`. Expenses inherit currency
  from their project and carry a `type` of `debit` (money out) or `credit` (money
  in). Amounts stay positive; the type supplies the direction.
- `GET /expenses` returns `{"items","nextOffset"}`. `items` is the current page;
  `nextOffset` is `null` on the last page. `GET /expenses/summary` returns
  per-project, per-currency totals with `totalCount`, `totalDebit`,
  `totalCredit`, and `netTotal`. `netTotal` is `totalCredit - totalDebit`.
  Amounts are in minor units and are formatted with the project currency.
- Organization-wide expenses use `GET /expenses` and `GET /expenses/summary`
  with project, tag, and date filters. Currency totals are never added across
  currencies; currency tabs switch the summary shown.
- The Sharing page lists `GET /orgs/{orgID}/credentials?kind=share`, creates
  organization/project shares, and revokes links. Generated URLs are shown only
  once, at creation.
- The organization page shows project names, currencies, and tags. Project tags
  are clickable and toggle the active server-side filter; the filter toolbar
  also accepts manual tag badges. Tags can be edited from each project card.
- Project expenses are opened from a project card.
- The project page loads its expenses and provides a New expense button,
  delete controls, tag/date filters, a filtered net total with credit and debit
  breakdowns, and 20-item pagination. Expense creation opens in a modal; the
  form is not shown inline and defaults to a debit with an option to record a
  credit. Filters use a compact toolbar, and tag entry creates removable badges
  on comma or Enter. Applying filters resets to the first page; creating or
  deleting reloads the current page and totals.
- `src/features/sharing/api.ts` calls the share create/list/status/revoke
  endpoints. `src/features/sharing/components/share-dialog.tsx` owns the
  create/copy/revoke flow, and `src/features/sharing/pages/shared-page.tsx`
  renders the dedicated read-only view.
- `src/lib/share-token.ts` parses `#share=`, stores the token in
  `sessionStorage`, strips it from the URL, and clears it when the page closes.
  `src/lib/api-client.ts` prefers `Authorization: Share` over the bearer token
  and never refreshes on a share request.
- `src/features/auth/error-message.ts` maps signup and login errors to safe
  messages.
- Success responses switch to the check-your-email state.
- The verification page reads `token` from the URL fragment and posts it to the
  API, then sends the user to `/login`. Verification emails also contain a
  6-digit code, but the UI does not render an OTP form yet.
- Resend returns `Retry-After: 60` and `retryAfterSeconds: 60` for all accepted
  requests.
- `/login` posts credentials to `/auth/login`; the backend returns an access
  token. `AuthProvider` stores it in `localStorage` and restores the session from
  `/auth/session`.
- Protected routes render inside `RequireSession`; the workspace sends `orgId`
  and the legacy `userId` query parameter while the backend migrates fully to
  bearer authentication.
- Expense amounts are entered in major units and converted to minor units using
  the currency exponent.

## Tests and checks

```bash
corepack pnpm format:check
corepack pnpm typecheck
corepack pnpm lint
corepack pnpm test
corepack pnpm build
```

Tests use Vitest and React Testing Library. `fetch` is mocked; the suite does not
touch the network.

## Project docs

- [`AGENTS.md`](AGENTS.md) — agent operating rules and definition of done
- [`docs/architecture.md`](docs/architecture.md) — structure, flow, API, decisions
- [`docs/engineering-standards.md`](docs/engineering-standards.md) — clean code,
  React, accessibility, testing

## Known limitations

- Access tokens are stateless and cannot be revoked before they expire; signing
  out clears the stored token only. The token is in `localStorage`, so it is
  readable by JavaScript if XSS occurs.
- No resend UI yet.
- No OTP input in the UI yet; code verification is API-only.
- No organization settings or membership screens.
- No standalone project management screens; project creation opens in a dialog
  on the organization page, tag editing is on project cards, and project expenses
  are on the project page.
- Project rename/delete is not implemented in the UI.
- No expense edit; create, list, and delete only.
- Project lists are capped at 100 with no pagination UI.
- Organization lists are capped at 100 and organization tag filtering applies
  within that page. A merged membership/org query would be needed at larger
  counts.
- Existing projects without a currency or tags read as USD and an empty tag
  list. Existing expenses without a type read as debit.
- No deployment or static-host SPA rewrite configuration yet.
