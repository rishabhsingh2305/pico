# pico-ui agent instructions

## Project snapshot

- React 19, TypeScript, Vite 8, Tailwind CSS 4, and shadcn/ui (`base-nova`).
- React Router 8 for client-side routing.
- Editorial “paper and ink” visual system: Bricolage Grotesque display type,
  Inter UI text, warm parchment surfaces, vermilion primary, moss credit, and
  acid-lime navigation. `/design` is the public living style tile.
- pnpm 12 via Corepack. Do not use npm or yarn.
- Vitest 5 and React Testing Library for UI tests.
- The backend is the Go service in `../picoservice`.
- Current scope is signup, login, email verification, an API console,
  organization list/create, a context-sensitive organization workspace with
  Projects, Expenses, Links, Media, Analytics, and Sharing, project debits and
  credits, organization short links, media uploads, and pixel analytics.
  An organization shows project names, currencies, and tags; opening a project
  shows that project's debits and credits. Projects are created in a dialog from
  the Projects page, own the currency used by their expenses, and own tags used
  to filter the project list. Organizations also carry tags, shown on their
  cards, editable by owners, and filterable with any-match semantics.
- `/orgs/:orgId` redirects to `/orgs/:orgId/projects`. The organization shell
  changes the sidebar to Projects, Expenses, Links, Media, Analytics, and
  Sharing.
  `/orgs/:orgId/dashboard` redirects to the organization-wide Expenses page.
  Expenses shows one ledger across all projects with project/tag/date filters,
  currency-grouped totals, and pagination. Monetary totals are never summed
  across currencies.
- Project expenses are debits (money out) or credits (money in). Amounts stay
  positive; the type carries direction. Existing records without a type are
  treated as debit. They support comma-separated tags (all must match), an
  inclusive local date range, and 20-item pagination. List responses return
  `items` and `nextOffset`; totals come from the separate
  `GET /expenses/summary` endpoint and must never be derived from a page.
  Creating or deleting reloads the current filter and totals.
- The project page shows only a New expense button. The create form appears in
  a modal, defaults to debit, can record a credit, closes on success or Cancel,
  and is not rendered inline.
- Projects have tags that can be added at creation, edited from the project
  card, and filtered server-side with any-match semantics. Clicking a project
  tag toggles it in the compact filter toolbar.
- `/api-docs` is a public, searchable, in-app API reference covering every
  backend endpoint. Content lives in typed data under `src/features/api-docs`.
- `/api` is a signed-in API console showing the API base URL, `/ping` and
  `/ready` health, and quick-start commands. It has no API key management or
  usage analytics yet.
- `/` redirects signed-in users to `/orgs`, the landing page.
- Organizations are created from a dialog opened by the New organization button
  on `/orgs`; the create form is never inline.
- `/orgs/:orgId/sharing` uses a compact list with status tabs and a details
  sheet for scopes, status, expiry, and creator. It supports creating
  replacement links and revoking links. Generated URLs are shown once only.
  Last-used is not displayed because share requests do not update it.
- Organization short links live at `/orgs/:orgId/links` and are managed by
  `link.viewer`, `link.editor`, and `link.admin` (owners use the wildcard). The
  short URL is public at the configured short-link origin under `/s/{slug}`;
  the UI never builds
  it from the UI origin. The list filters by alias prefix and any-match tags.
  Link aliases are immutable. Delete is a tombstone, so the alias is not reused.
  QR codes are rendered client-side from `shortUrl`. The table shows a 30-day
  click count from `GET /orgs/{orgID}/analytics/links`, fetched once for the
  visible page; missing links render as zero.
- Organization media lives at `/orgs/:orgId/media` and is managed by
  `media.viewer`, `media.editor`, and `media.admin` (owners use the wildcard).
  The page is a card grid with image thumbnails, type tiles for other files,
  any-match tag filtering, 20-item pagination, preview, metadata editing,
  replace, and delete. Create/replace/retry use a dialog with direct B2 upload
  progress via `XMLHttpRequest`; bytes never pass through the API. The presigned
  URL carries its own authorization, so the upload helper must not add a bearer
  token. The extension is included as a tag; replacing a file with a different
  type prompts a tag update. HTML/script previews open on the media origin in a
  new tab, never in an iframe. Media is public to anyone with its URL.
- Organization pixels live at `/orgs/:orgId/analytics`; opening one shows the
  capture dashboard. Sources are managed by `analytics.viewer`,
  `analytics.editor`, and `analytics.admin` (owners use the wildcard). The list
  fetches 30-day totals once for the visible page. The dashboard filters by
  date range, event, device, country, referrer, and bot status, shows total/human/
  bot KPIs, a Recharts time series grouped by hour or day, and country/device/
  traffic/referrer breakdowns. Counts come from Bunny logs and lag the next
  ingestion run. The UI displays `pixelUrl`/`pixelPath` from the API and never
  builds the pixel origin itself; do not put sensitive data in pixel URLs.
- Verification emails contain a link and a 6-digit code. The UI verifies via
  the link only; `POST /auth/verify-email/otp` is API-only for now. Resend
  rotates the code and returns `Retry-After: 60`.
- Organization settings, memberships, project rename/delete, and expense edit are
  not implemented yet. Organization creation opens in a dialog from the New
  organization button; the form is not rendered inline.
- Login posts to `/auth/login`; the backend returns a 30-minute access token and
  a 30-day refresh token. `AuthProvider` stores both in `localStorage`,
  `requestJSON` sends the access token as `Authorization: Bearer` and refreshes
  once on `401`, and the session is restored from `/auth/session` on load.
  Profile routes are `/users/me`; no request sends a `userId` query parameter.

## Read first

- `docs/architecture.md` — structure, request flow, API integration, decisions.
- `docs/engineering-standards.md` — clean code, React, accessibility, testing.
- `../picoservice/README.md` — backend API contract and local setup.

## Commands

| Command                      | Purpose                             |
| ---------------------------- | ----------------------------------- |
| `corepack pnpm dev`          | Start the Vite dev server           |
| `corepack pnpm test`         | Run Vitest once                     |
| `corepack pnpm test:watch`   | Run Vitest in watch mode            |
| `corepack pnpm typecheck`    | Type-check the app                  |
| `corepack pnpm lint`         | Run ESLint                          |
| `corepack pnpm format`       | Format with Prettier                |
| `corepack pnpm format:check` | Verify formatting                   |
| `corepack pnpm build`        | Type-check and build for production |
| `corepack pnpm preview`      | Preview the production build        |

## Structure

```text
src/
├── app/                    # Router, workspace shell layout, query client/keys, providers
├── components/
│   ├── app-shell.tsx         # Sidebar workspace shell for signed-in screens
│   ├── page-header.tsx       # Shared page title and actions
│   ├── brand.tsx             # Shared Pico wordmark
│   ├── code-snippet.tsx      # Shared code + copy block
│   ├── copy-button.tsx       # Shared clipboard feedback button
│   ├── date-range-picker.tsx # Preset/custom date range picker
│   ├── select-field.tsx      # Themed select with popover menu
│   ├── tag-input.tsx         # Shared badge-style tag entry
│   ├── ui/                   # Generated shadcn primitives
│   └── theme-provider.tsx    # Existing theme provider
├── features/
│   ├── analytics/          # Pixel source list/create and capture dashboard
│   ├── api-docs/           # Public searchable API reference
│   ├── auth/               # Signup, login, verification, session
│   ├── design-system/      # Public palette/type/pattern style tile
│   ├── developer/          # API console, health checks, quick start
│   ├── expenses/           # Expenses, debit/credit, filters, totals, money
│   ├── links/              # Organization short links, filters, QR codes
│   ├── orgs/               # Organization list, workspace layout, expenses
│   └── projects/           # Inline project list/create, tags, filters
├── hooks/                  # Shared hooks and page title
├── lib/                    # Framework-free utilities and API client
└── test/                   # Vitest setup
```

Boundaries:

- `lib/` must not import features or components.
- Feature code may import `lib/`, `components/ui/`, and its own files.
- Feature modules must not import another feature's internals. Extract shared
  code only after a second real use.
- `components/ui/` contains generated shadcn primitives. Add components with
  the shadcn CLI; do not hand-edit them except for generated-code fixes.
- Pages live in `src/features/<feature>/pages`; route registration lives in
  `src/app/router.tsx`.
- Tests are colocated as `*.test.ts` or `*.test.tsx` next to the code they cover.

## Non-negotiable rules

- **Clean code:** KISS and YAGNI first. Apply DRY after the third real
  repetition. Keep components and functions small and explicit.
- **TypeScript:** no `any`. Use explicit API types and type-only imports.
  `verbatimModuleSyntax` and `erasableSyntaxOnly` are enabled.
- **API calls:** only feature `api.ts` modules may call `requestJSON`. Components
  never call `fetch` directly. Use `ApiError` and map statuses to safe messages.
- **Queries:** read server data with TanStack Query. Keep query keys in
  `src/app/query-keys.ts` and derive them from IDs and filters. Use
  `invalidateQueries` after mutations. Do not copy server data into local state
  unless it is genuinely UI-owned.
- **List totals:** expense list responses return `items` and `nextOffset` only.
  `totalCount`, `totalDebit`, `totalCredit`, and `netTotal` come from
  `GET /expenses/summary` over the full filtered set. Never derive them from the
  current page. Applying filters resets pagination; changing pages must not
  refetch the summary. Dashboard summaries must group minor-unit totals by
  project currency and never add amounts across currencies.
- **Project summary mapping:** when a project list is paginated, pass the current
  page's IDs as `projectIds` and merge summary rows by `projectId`. Zero-fill
  projects with no matching expenses; never rely on row order.
- **Tag filters:** project and organization tags filter server-side with
  any-match semantics; expense tags require all tags to match. Keep this
  difference explicit in the UI and docs.
- **State:** local React state for UI state; TanStack Query for server data.
  Query keys live in `src/app/query-keys.ts`, and the provider wraps the app in
  `src/app/query-provider.tsx`. Do not add another global store. The
  authenticated session lives in `AuthProvider`, restores from `/auth/session`,
  and stores the access and refresh tokens in `localStorage`. Never store
  passwords there.
- **Forms:** controlled fields with a small pure validation function. Mirror
  backend constraints (name 120 bytes, email 254 bytes, password 8–72 bytes).
  Use the shared `SelectField` for dropdowns; native `<select>` popups ignore
  the theme.
  Projects own a currency; expense amounts are positive decimal values converted
  to integer minor units using that project currency, and each expense carries a
  debit or credit type. Organizations and projects share the tag input and the
  20-tag/32-byte limits. Expense filters use removable tag badges where all must
  match, and one date range picker with presets or a custom range; its inclusive
  local dates convert to RFC 3339 day bounds. The server remains authoritative.
- **Accessibility:** every input has a label. Use `aria-invalid`,
  `aria-describedby`, keyboard submit, visible focus, and an alert role for
  errors.
- **Styling:** Tailwind utilities and shadcn tokens. Use `cn`; do not add
  hardcoded colors outside the theme. Support light and dark mode. Use
  `font-display` with `text-display`, `text-title`, `text-metric`,
  `text-metric-fluid` (container-relative project net), `text-heading`, or
  `text-label` instead of one-off display sizes. Credit is `chart-2`, debit is
  `primary`. Keep `/design` in sync when tokens change.
- **Routing:** register routes in `src/app/router.tsx`. `/` redirects to
  `/orgs`; `/orgs` is the landing page. Protected routes render inside
  `RequireSession`. Global pages render inside `WorkspaceLayout`; organization
  pages render inside `OrgWorkspaceLayout`, which supplies its own
  context-sensitive sidebar. Individual pages must not wrap themselves in
  `AppShell`. Organization pages read the current organization from
  `useOrgWorkspace` instead of fetching it again.
  `/orgs/:orgId` redirects to `/orgs/:orgId/projects`; the legacy
  `/orgs/:orgId/dashboard` route redirects to `/orgs/:orgId/expenses`.
- **Environment:** only `VITE_*` variables belong in the browser bundle. They are
  public. Never put secrets in the UI. Keep `.env.example` current.
- **Tests:** every behavior change needs a test. Mock `fetch`; never call a real
  network or external service. Cover success, validation, and error paths.
- **Dependencies:** prefer the existing stack. Justify new dependencies, verify
  maintenance, and update the lockfile with pnpm.
- **Docs:** update `README.md`, `docs/architecture.md`,
  `docs/engineering-standards.md`, and this file when routes, API contracts,
  architecture, or conventions change. API contract changes must also update
  `src/features/api-docs/content.ts` so the public guide stays accurate.
- **Generated files:** do not edit `node_modules`, `dist`, or lockfiles by hand.
  Do not edit `src/components/ui/` except to fix generated-code issues.

## Clean code and modularity

These are standing rules for all changes, not feature-specific advice.

- **Separate fetching from rendering:** route components compose, hooks own data
  fetching, and presentational components receive data and callbacks.
- **One source for query keys:** register React Query keys in
  `src/app/query-keys.ts`; do not build ad hoc key arrays in components.
- **No N+1 requests:** when a bulk endpoint exists, fetch once for the visible
  page or list instead of issuing one request per row.
- **Explicit states:** render loading, empty, error, and forbidden states
  deliberately. Do not let an optional panel break the whole page.
- **Keep business rules server-side:** the UI formats and composes data; it does
  not recompute server aggregates or decide authorization.
- **Feature-local structure:** keep types, API calls, validation, and error
  mapping inside `src/features/<feature>/`; shared UI belongs in
  `src/components/`.
- **Small components:** keep JSX focused. Extract hooks, helpers, and
  subcomponents before a component becomes a catch-all.
- **Accessible by default:** labels, keyboard behavior, focus states, and alerts
  are part of the implementation, not a later cleanup.
- **Tests at the right layer:** pure helpers get unit tests, components get
  Testing Library tests, and fetch behavior is mocked. Cover success,
  validation, and error paths.
- **Docs follow contracts:** update `README.md`, `docs/architecture.md`, and this
  file when routes, API contracts, or conventions change. Update
  `src/features/api-docs/content.ts` for API changes.

## Adding a page or feature

1. Add types and the API function under `src/features/<feature>/`.
2. Add pure validation and error mapping where needed.
3. Build small components and a page. Keep JSX free of business rules.
4. Register the route in `src/app/router.tsx`.
5. Add colocated Vitest + Testing Library tests.
6. Update the docs and `README.md` if the contract or setup changed.
7. Run `format:check`, `typecheck`, `lint`, `test`, and `build`.

## Definition of done

- [ ] Behavior is covered by tests.
- [ ] `corepack pnpm typecheck` passes.
- [ ] `corepack pnpm lint` passes.
- [ ] `corepack pnpm test` passes.
- [ ] `corepack pnpm build` passes.
- [ ] `corepack pnpm format:check` passes.
- [ ] Accessibility and mobile layout were checked.
- [ ] No secrets, `.env` files, `dist/`, or unrelated generated changes.
- [ ] Docs are updated when the contract or architecture changes.
