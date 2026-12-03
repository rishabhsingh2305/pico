# picoservice

A small Go REST API running as an AWS Lambda function behind a public Lambda
Function URL, plus scheduled Lambdas that aggregate link clicks and pixel
captures from Bunny CDN logs and clean up expired media. Routing is handled by
[chi](https://github.com/go-chi/chi), with a small adapter that translates
Function URL events into standard `net/http` requests. MongoDB Atlas stores
users, organizations, memberships, projects, expenses, short links, analytics
sources, hourly analytics counts, and media metadata. Media bytes live in a
private Backblaze B2 bucket served publicly through Bunny CDN.

## Endpoints

All request and response bodies are JSON, except the public short-link
redirect, which returns `302` with no body, and the public pixel, which returns
`image/gif`. List responses accept `limit` and `offset` query parameters
(default `20`, maximum `100`). Expense, link, analytics, and media lists use
`{"items":[...],"nextOffset":...}`; expense totals come from
`GET /expenses/summary`. Read endpoints also support `HEAD`, except the email
verification action, which is `POST` only.

When pico-ui is running, open `http://localhost:5173/api-docs` for a searchable
in-app API guide with endpoint examples and copy buttons. This README remains the
canonical API contract.

### Health

| Method | Path     | Response                                                              |
| ------ | -------- | --------------------------------------------------------------------- |
| GET    | `/ping`  | `{"message":"pong"}` (`200`)                                          |
| HEAD   | `/ping`  | empty body (`200`)                                                    |
| GET    | `/ready` | `{"status":"ok"}` (`200`) or `{"error":"database unavailable"}` (`503`) |
| HEAD   | `/ready` | empty body (`200` or `503`)                                           |

### Authentication

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/auth/login` | Sign in with `{"email","password"}`; returns `{"accessToken","refreshToken","tokenType","user","expiresAt","refreshExpiresAt","orgs"}` and sets `pico_auth` and `pico_refresh` cookie fallbacks |
| `POST` | `/auth/refresh` | Exchange `{"refreshToken":"..."}` or the `pico_refresh` cookie for a new access and refresh token |
| `POST` | `/auth/logout` | Clear both auth cookies (`204`); the client clears its stored tokens |
| `GET` | `/auth/session` | Return the current user, token expiry, and `orgs` role map from `Authorization: Bearer` or the cookie, or `401` |

Access tokens are HS256 JWTs valid for 30 minutes and carry `sub`, `iss`,
`aud=picoservice-api`, `type=access`, and `orgs`. The `orgs` map is capped at 20
organizations to keep the header small. Refresh tokens are valid for
30 days with `type=refresh`. Refreshing re-queries the user's memberships, so a
role change takes effect within one access-token lifetime. Login requires a
verified email: wrong credentials return `401 invalid email or password`, and
unverified accounts return `403 email not verified`. Tokens are stateless;
logout and refresh rotation do not revoke already-issued tokens.

### Users

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/users` | Register with `{"name","email","password"}`; sends a verification email |
| `GET` | `/users/me` | Get the authenticated user |
| `PATCH` | `/users/me` | Change `name` and/or `email`. Changing the email resets verification |
| `POST` | `/users/me/password` | Change password with `currentPassword` and `newPassword` |

Protected routes use `Authorization: Bearer` (or the `pico_auth` cookie
fallback). The actor is always the token `sub`; `?userId=` is not accepted as
identity. There is no global user directory.

Passwords are bcrypt-hashed. Password hashes are never returned. There is no
`DELETE /users` yet. User responses include `emailVerified`.

### Email verification

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/auth/verify-email` | Verify with `{"token":"..."}` from the UI link |
| `POST` | `/auth/verify-email/otp` | Verify with `{"email":"...","code":"123456"}` |
| `POST` | `/auth/verify-email/resend` | Resend with `{"email":"..."}`; returns `202 {"status":"sent","retryAfterSeconds":60}` with `Retry-After: 60`, throttled to once per 60 seconds |

Verification links contain a signed JWT valid for 24 hours and return
`{"status":"verified","userId":"...","email":"..."}`. Signup creates the user
as unverified. The same email also contains a 6-digit code valid for 10 minutes
with at most 5 failed attempts. Changing the
email marks the account unverified and sends a new link and code. Resend
responses are deliberately generic so they do not reveal whether an email is
registered.

### Organizations

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/orgs` | Create `{"name","tags"}`; the actor becomes owner and a membership is created |
| `GET` | `/orgs?tags=food,travel` | List orgs the actor belongs to; filters: `tags` (any match) |
| `GET` | `/orgs/{orgID}?orgId={orgID}` | Get an org; any role |
| `PATCH` | `/orgs/{orgID}?orgId={orgID}` | Partial update of `name` and/or `tags`; requires `org.admin` or the owner wildcard |

Organization tags are trimmed, deduplicated, sorted, and capped at 20 items with
a 32-byte limit per tag. `tags=food,travel` returns organizations matching
**any** of the requested tags. `tags: []` on PATCH clears all tags. Existing
organizations without a tags field read as an empty list.

Path-scoped org routes repeat `orgId` in the query and it must match the path.
`RequireOrgAccess` reads the tenant from `?orgId=`, the feature roles from the
token's `orgs` map, and the required unit permission from `routes.yml`.

There is no `DELETE /orgs`.

### Memberships

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/orgs/{orgID}/members?orgId={orgID}` | Add `{"userId":"...","roles":{"expense":"editor"}}`; requires `member.admin` or the owner wildcard. `roles` defaults to the legacy editor map |
| `GET` | `/orgs/{orgID}/members?orgId={orgID}` | List members; owner and `member.viewer`/`member.admin` |
| `PATCH` | `/orgs/{orgID}/members/{memberUserID}?orgId={orgID}` | Replace `{"roles":{"project":"viewer","expense":"editor"}}`; requires `member.admin`; the owner cannot change |
| `DELETE` | `/orgs/{orgID}/members/{memberUserID}?orgId={orgID}` | Remove a member; requires `member.admin`; the owner cannot be removed |

Membership roles are feature-scoped: `{"org":"viewer","member":"admin","project":"editor","expense":"viewer","link":"viewer"}`. The org's `userId` is the `owner`, which is implicit, has every feature role, is never stored as a membership role, and is written as `"*"` in access tokens. The member response uses `owner: true` for the owner and `roles` for everyone else.

`member.admin` is a high-trust role: it can add and remove members and assign their feature roles, so grant it only to trusted administrators. The owner cannot be added, removed, or have their roles changed.

### Sharing

Share links are opaque credentials. The raw token is returned once and stored
only as a SHA-256 hash. The recipient can read the shared resource through the
existing API routes.

| Method | Path | Permission | Description |
| --- | --- | --- | --- |
| `POST` | `/orgs/{orgID}/shares?orgId={orgID}` | `shares.create` | Create a link. Returns the raw token once |
| `GET` | `/orgs/{orgID}/shares?orgId={orgID}` | `shares.list` | List links without tokens |
| `GET` | `/orgs/{orgID}/shares/status?orgId={orgID}&resourceType=expense&resourceIds=...` | `shares.status` | Bulk “is this resource shared?” lookup |
| `GET` | `/orgs/{orgID}/credentials?orgId={orgID}&kind=share&...` | `shares.credentials` | Filter links by kind, resource type, IDs, and active state |
| `DELETE` | `/orgs/{orgID}/shares/{shareID}?orgId={orgID}` | `shares.revoke` | Revoke a link |

Create body:

```json
{
  "resourceType": "project",
  "resourceId": "project-1",
  "name": "Client review",
  "expiresAt": "2026-12-31T23:59:59Z"
}
```

`resourceType` is `org`, `project`, or `expense`. Scopes are derived server-side.
`expiresAt` defaults to 30 days and is capped at 365 days. The create response
returns the raw `token` and a `sharePath` such as
`/shared?orgId=org-1&projectId=project-1&resourceId=project-1&resourceType=project#share=pico_share_...`.
Each client turns that path into a link on its own origin.

The recipient sends:

```http
GET /expenses/expense-42?orgId=org-1
Authorization: Share <opaque-token>
```

Share scopes:

| Share type | Read routes |
| --- | --- |
| `org` | org, projects, expenses, summary |
| `project` | project, project expenses, summary |
| `expense` | one expense, its project, the org |

A project share forces the project filter. An expense share can only read the
expense ID it was created for. Share responses omit `userId`.

The `share` feature governs management:

```yaml
share:
  viewer: [shares.list, shares.status, shares.credentials]
  admin: [shares.list, shares.status, shares.credentials, shares.create, shares.revoke]
```

The owner wildcard covers everything.

### Short links

Short links are public redirects managed by an organization. Anyone with the
URL can open it without authentication. Creating, listing, editing, disabling,
and deleting require a `link.*` role.

| Method | Path | Permission | Description |
| --- | --- | --- | --- |
| `POST` | `/orgs/{orgID}/links?orgId={orgID}` | `links.create` | Create `{"url","slug","title","tags"}` |
| `GET` | `/orgs/{orgID}/links?orgId={orgID}` | `links.list` | List links; filters: `q` (alias prefix), `tags` (any match) |
| `GET` | `/orgs/{orgID}/links/{linkID}?orgId={orgID}` | `links.get` | Get one link |
| `PATCH` | `/orgs/{orgID}/links/{linkID}?orgId={orgID}` | `links.update` | Update `url`, `title`, `tags`, or `disabled` |
| `DELETE` | `/orgs/{orgID}/links/{linkID}?orgId={orgID}` | `links.delete` | Tombstone a link |
| `GET` | `/orgs/{orgID}/analytics/links?orgId={orgID}&ids=...` | `links.stats` | Click totals for up to 100 links |
| `GET` | `/s/{slug}` | public | Redirect to the destination |

Create body:

```json
{
  "url": "https://example.com/page",
  "slug": "launch",
  "title": "Launch page",
  "tags": ["marketing"]
}
```

`url` must be `http` or `https` and at most 2048 bytes. An omitted `slug`
generates a random 7-character alias. Custom aliases are 3–32 lowercase
letters, digits, or hyphens, start and end alphanumeric, are globally unique,
and cannot be changed after creation. `title` is optional and capped at 120
bytes. Tags use the shared 20-item, 32-byte limits. Duplicate aliases return
`409`.

List responses use `{"items":[],"nextOffset":20}`. `q` matches the start of the
alias; `tags` matches any listed tag. `nextOffset` is `null` on the last page.

`PATCH` accepts any subset of `url`, `title`, `tags`, and `disabled`; at least
one field is required, and `slug` is rejected. `disabled: true` stops the
redirect and `false` re-enables it. `DELETE` tombstones the record: it is
hidden from lists, returns `404` on redirect, and its alias stays reserved.

The redirect is public and returns:

```http
HTTP/1.1 302 Found
Location: https://example.com/page
Cache-Control: public, max-age=0, s-maxage=600
X-Robots-Tag: noindex
```

Missing, disabled, and deleted aliases return `404 {"error":"link not found"}`.
`shortUrl` uses `SHORT_BASE_URL` when set, for example
`https://link.uppixl.com/s/launch`. If it is unset, the API request origin is
used, which is convenient for local development.

When `SHORT_BASE_URL` is set, successful create, update,
disable/enable, and delete requests purge the exact public URL through the
Bunny.net API using `BUNNY_API_KEY`. The purge is best-effort: a Bunny failure
is logged and the link mutation still succeeds. The redirect sends
`Cache-Control: public, max-age=0, s-maxage=600`: browsers revalidate
immediately, while Bunny caches the edge response for 10 minutes when it follows
origin headers. Disable Bunny error caching so a `404` is not cached before a
link exists.

The `link` feature governs management:

```yaml
link:
  viewer: [links.list, links.get, links.stats]
  editor: [links.list, links.get, links.stats, links.create, links.update]
  admin: [links.list, links.get, links.stats, links.create, links.update, links.delete]
```

### Media

Media objects are organization-owned files stored in a private Backblaze B2
bucket. The bucket uses its S3-compatible API and is read publicly through a
Bunny pull zone configured with S3 authentication. The API stores metadata and
issues presigned upload URLs; file bytes never pass through Lambda.

| Method | Path | Permission | Description |
| --- | --- | --- | --- |
| `POST` | `/orgs/{orgID}/media?orgId={orgID}` | `media.create` | Create metadata and issue an upload URL |
| `GET` | `/orgs/{orgID}/media?orgId={orgID}` | `media.list` | List media; filters: `tags` (any match) |
| `GET` | `/orgs/{orgID}/media/{mediaID}?orgId={orgID}` | `media.get` | Get one media record |
| `POST` | `/orgs/{orgID}/media/{mediaID}/upload?orgId={orgID}` | `media.upload` | Retry or replace the upload |
| `POST` | `/orgs/{orgID}/media/{mediaID}/complete?orgId={orgID}` | `media.complete` | Verify and publish the upload |
| `PATCH` | `/orgs/{orgID}/media/{mediaID}?orgId={orgID}` | `media.update` | Update `name`, `tags`, `disposition`, or `expiresAt` |
| `DELETE` | `/orgs/{orgID}/media/{mediaID}?orgId={orgID}` | `media.delete` | Delete the object and record |

Create body:

```json
{
  "name": "launch.mp4",
  "contentType": "video/mp4",
  "size": 10485760,
  "disposition": "inline",
  "expiresAt": "2026-12-31T23:59:59Z",
  "tags": ["mp4", "video", "marketing"]
}
```

Create returns the pending record and an upload target:

```json
{
  "media": {"id": "...", "status": "pending", "url": "", "...": "..."},
  "upload": {
    "url": "https://s3...backblazeb2.com/...",
    "method": "PUT",
    "headers": {
      "Content-Type": "video/mp4",
      "Content-Length": "10485760",
      "Content-Disposition": "inline; filename=\"launch.mp4\"; filename*=UTF-8''launch.mp4"
    },
    "expiresAt": "..."
  }
}
```

The client PUTs the raw file to `upload.url` with exactly those headers, then
calls `POST .../complete`. Complete HEADs the object, checks the size and
`LastModified`, and returns the record with `status: "ready"` and the public
`url`. Complete is idempotent. It returns `409` when the object is missing or
older than the upload intent, and `400` when the size does not match.

The B2 bucket needs a CORS rule that allows `PUT` and the signed headers returned
by the upload target (at minimum `content-type` and `content-disposition`) from the UI origins. The Bunny
pull zone must use the bucket's S3 host as its origin, enable S3 authentication
with a read-only application key, and block root path access. The API's B2
application key needs read, write, list, and delete permissions. Configure a
Bunny cache TTL and a B2 lifecycle rule that keeps only the last object version.
If the UI fetches media bytes cross-origin (rather than using `<img>` or
`<video>` tags), enable CORS on the Bunny pull zone as well.

`POST .../upload` returns a new upload target. For `pending` media it retries
the initial upload; for `ready` media it starts a replacement. The old file
stays live until the replacement completes, and the object key and public URL
stay the same. `Content-Type`, `Content-Length`, and the optional
`Content-Disposition` are signed into the presigned URL, so B2 rejects a body
or type that differs from the intent.

`disposition` controls how the public URL opens: `inline` displays, `attachment`
downloads, and `auto` leaves the header unset so the browser decides from the
content type. The server stores this header on the B2 object. Changing
`disposition` or `name` on a ready file rewrites the object metadata through a
server-side S3 copy and purges the Bunny URL, without re-uploading bytes. The
filename in `Content-Disposition` comes from `name`.

`expiresAt` is an RFC 3339 timestamp. Omitted or `null` means permanent.
`PATCH {"expiresAt": null}` makes a temporary file permanent. Expired media are
deleted by the scheduled cleanup job.

Media tags are lowercase, trimmed, deduplicated, sorted, capped at 20 items and
32 bytes each, and at least one tag is required. The file extension is expected
to be one of the tags, for example `["mp4","video","marketing"]`; the server
does not verify which tag is the extension. `tags=mp4,video` uses any-match
filtering. When a file is replaced with a different type, update the extension
tag with `PATCH` after `complete`.

Lists return `{"items":[],"nextOffset":20}`. `url` is empty until the object is
ready; after complete it is the public Bunny CDN URL. Media is readable by
anyone with that URL, so treat the URL as the sharing capability. Media URLs are
opaque and independent; HTML bundles that rely on relative asset paths are not
supported.

`DELETE` hides the record immediately, deletes every B2 object version, purges
the exact Bunny URL, and hard-deletes the MongoDB record. If cleanup fails, the
record stays `deleting` and the scheduled job retries.

The `media` feature governs management:

```yaml
media:
  viewer: [media.list, media.get]
  editor: [media.list, media.get, media.create, media.upload, media.complete, media.update]
  admin: [media.list, media.get, media.create, media.upload, media.complete, media.update, media.delete]
```

Media roles are explicit grants; they are not part of the default member role
map. The owner wildcard covers all media permissions.

The cleanup job runs every 15 minutes. It deletes `ready` media whose
`expiresAt` has passed, abandoned `pending` uploads older than 24 hours, and
records left in `deleting` after a failed cleanup. B2 lifecycle rules should
keep only the last object version so replaced versions do not accumulate.

Upload limits are 1 GiB per file. There is no multipart or resumable upload in
v1.

pico-ui exposes this API at `/orgs/:orgId/media` as a media library: a card
grid with image thumbnails, tag filtering, upload/replace dialogs with progress,
preview, metadata editing, and delete. HTML and script previews open on the
media origin in a new tab rather than inside the app.

### Link analytics

Click counts come from the Bunny Logging API v2. The public redirect is still
stateless and does not write to MongoDB; cached redirects are counted from the
edge logs.

`GET /orgs/{orgID}/analytics/links?orgId={orgID}&ids=id1,id2&from=...&to=...`
returns click totals per link:

```json
{
  "items": [
    { "linkId": "64f...", "clicks": 42 }
  ]
}
```

`ids` is required, comma-separated, and capped at 100. `from` and `to` are RFC
3339 timestamps; the default range is the last 30 days and the maximum is 365
days. Links without data are omitted and should be rendered as zero. The
endpoint requires `links.stats`, which is granted to all link roles.

Ingestion is a separate scheduled Lambda, `AnalyticsFunction`. It runs every 15
minutes at `:00`, `:15`, `:30`, and `:45` UTC, processes one hour at a time, and
stores one document per link per hour in `link_clicks_hourly`. It also keeps the
watermark and lease in
`link_analytics_state`. The same run also processes `/p/` pixel capture logs.
The job:

- queries Bunny logs for the configured short-link host and `/s/` path;
- queries the same host and `/p/` path for pixel captures;
- filters to `2xx` and `3xx` responses;
- deduplicates by Bunny `requestId` in memory;
- resolves slugs and pixel keys in batches, including deleted links;
- recomputes hourly counts and upserts them with `$max`.

Empty hours are successful. They create no click documents and advance the
watermark. Bunny errors never advance the watermark. `GET /s/{slug}` and
`GET /p/{key}` remain stateless; no writes happen on the request path.

Bunny Logging must be enabled on the pull zone. Configure `BUNNY_PULL_ZONE_ID`;
`BUNNY_API_KEY` must be able to read logs. `BUNNY_PULL_ZONE_ID` is optional and
empty disables the scheduled job.

The job can be run manually with:

```bash
make analytics
```

To recompute a specific closed UTC range, use the backfill flags:

```bash
make analytics APP_ENV=prod ARGS='--from 2026-11-21T21:00:00Z --to 2026-11-21T22:00:00Z'
```

Backfill does not move the scheduled job watermark; it only recomputes clicks
and captures for the requested complete hours.

### Pixel analytics

Pixels are named capture sources with an allowlisted event list. Each source
gets a 16-character key and a public URL such as
`https://link.uppixl.com/p/k7m2p9q4r8s1t6v3`. A source can record many events:

```text
/p/{key}?event=view
/p/{key}?event=click
/p/{key}?event=signup
```

An omitted `event` defaults to `view`. Events not in the source allowlist, or
invalid event names, are ignored during ingestion. The pixel response is always
a 1x1 transparent GIF and never reads MongoDB. It is sent with
`Cache-Control: no-store, max-age=0` so every request can reach the edge and be
logged. Captures appear after the next ingestion run.

| Method | Path | Permission | Description |
| --- | --- | --- | --- |
| `POST` | `/orgs/{orgID}/analytics/sources?orgId={orgID}` | `analytics.create` | Create `{"name","description","events"}` |
| `GET` | `/orgs/{orgID}/analytics/sources?orgId={orgID}` | `analytics.list` | List sources; filter: `q` (name prefix) |
| `GET` | `/orgs/{orgID}/analytics/sources/{sourceID}?orgId={orgID}` | `analytics.get` | Get one source |
| `PATCH` | `/orgs/{orgID}/analytics/sources/{sourceID}?orgId={orgID}` | `analytics.update` | Update name, description, events, or `disabled` |
| `DELETE` | `/orgs/{orgID}/analytics/sources/{sourceID}?orgId={orgID}` | `analytics.delete` | Delete the source record |
| `GET` | `/orgs/{orgID}/analytics/sources/{sourceID}/stats?orgId={orgID}` | `analytics.stats` | Capture totals, series, and breakdowns |
| `GET` | `/orgs/{orgID}/analytics/stats?orgId={orgID}&ids=...` | `analytics.bulk_stats` | Capture totals for up to 100 sources |
| `GET` | `/p/{key}?event=...` | public | Record a capture; returns a 1x1 GIF |

Create body:

```json
{
  "name": "Homepage CTA",
  "description": "Top hero button",
  "events": ["view", "click", "signup"]
}
```

`name` uses the shared 120-byte limit. `description` is optional and capped at
280 bytes. Events are lowercased and deduplicated, use letters, digits, dots,
underscores, or hyphens, and are capped at 20. An empty list defaults to
`["view"]`. List responses use `{"items":[],"nextOffset":20}`.

`GET .../{sourceID}/stats` accepts `from`, `to`, `interval=hour|day`, `event`,
`country` (comma-separated alpha-2 codes), `device`
(`desktop,mobile,tablet,bot,unknown`), `bot=true|false`, and `referrer` (exact
host; `direct` when absent). The default range is the last 30 days and the
maximum is 365 days. The response is:

```json
{
  "total": 128,
  "series": [{ "bucket": "2026-11-22T00:00:00Z", "count": 54 }],
  "events": [{ "event": "click", "count": 81 }],
  "breakdowns": {
    "countries": [{ "value": "IN", "count": 96 }],
    "devices": [{ "value": "mobile", "count": 72 }],
    "bots": [{ "value": "false", "count": 120 }],
    "referrers": [{ "value": "twitter.com", "count": 44 }]
  }
}
```

Counters live in `analytics_captures_hourly`, with one row per source, event,
hour, country, device, bot flag, and referrer host. The series only includes
buckets with data. This is a counts-only v1: there are no unique visitors,
funnels, raw log reads, or custom properties.

The `analytics` feature governs management:

```yaml
analytics:
  viewer: [analytics.list, analytics.get, analytics.stats, analytics.bulk_stats]
  editor: [analytics.list, analytics.get, analytics.stats, analytics.bulk_stats, analytics.create, analytics.update]
  admin: [analytics.list, analytics.get, analytics.stats, analytics.bulk_stats, analytics.create, analytics.update, analytics.delete]
```

### Projects

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/projects?orgId={orgID}` | Create `{"name","currency","tags"}` |
| `GET` | `/projects?orgId={orgID}` | List projects; filters: `tags` (any match) |
| `GET` | `/projects/{projectID}?orgId={orgID}` | Get a project |
| `PATCH` | `/projects/{projectID}?orgId={orgID}` | Partial update of `name` and/or `tags` |

Project `currency` is a three-letter ISO code. Expenses inherit it and cannot
change it. Tags are trimmed, deduplicated, sorted, and capped at 20 items with a
32-byte limit per tag. `tags=food,travel` returns projects matching **any** of
the requested tags. This differs from expense tag filtering, which requires all
tags to match.

There is no project delete endpoint.

### Expenses

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/expenses?orgId={orgID}` | Create an expense |
| `GET` | `/expenses?orgId={orgID}` | List expenses; filters: `projectId`, `projectIds`, `tags`, `tag`, `from`, `to` |
| `GET` | `/expenses/summary?orgId={orgID}` | Totals grouped by project and currency; same filters |
| `GET` | `/expenses/{expenseID}?orgId={orgID}` | Get an expense |
| `PATCH` | `/expenses/{expenseID}?orgId={orgID}` | Update fields |
| `DELETE` | `/expenses/{expenseID}?orgId={orgID}` | Delete an expense |

Expense body fields:

```json
{
  "projectId": "64f...",
  "type": "debit",
  "amount": 1299,
  "description": "Lunch",
  "tags": ["food", "travel"],
  "spentAt": "2026-01-02T12:30:00Z"
}
```

`type` is `debit` for money out or `credit` for money in. If it is omitted on
create, it defaults to `debit` so existing clients keep working. Records without
a type are also treated as debit when read and aggregated. `amount` is a
positive integer in minor units; `type` carries the direction. `currency` is
derived from the project. Tags are trimmed, deduplicated, sorted, and capped at
20 items. `spentAt` is required and uses RFC 3339.

`PATCH /expenses/{expenseID}` accepts any subset of `projectId`, `type`,
`amount`, `description`, `tags`, and `spentAt`; at least one field is required,
and `currency` cannot change.

`GET /expenses` accepts `tags=food,travel` (or repeated `tags` parameters) and
requires every listed tag to match. `tag` remains as a single-tag fallback.
`from` and `to` are inclusive RFC 3339 bounds. `projectId` selects one project;
`projectIds` selects several as a comma-separated list (or repeated parameter),
up to 100 IDs. Do not send both. The list response contains only the current page
and `nextOffset`:

```json
{
  "items": [],
  "nextOffset": 20
}
```

`nextOffset` is `null` on the last page. List responses do not compute totals.

`GET /expenses/summary` accepts the same filters, has no pagination, and returns
totals grouped by project and currency:

```json
{
  "items": [
    {
      "projectId": "64f...",
      "currency": "INR",
      "totalCount": 42,
      "totalDebit": 100000,
      "totalCredit": 123456,
      "netTotal": 23456
    }
  ]
}
```

`totalDebit` and `totalCredit` are sums in minor units. `netTotal` is
`totalCredit - totalDebit`. Amounts are never added across currencies.

### Common behavior

- Error body: `{"error":"message"}`.
- Success statuses: `200`, `201`, `202`, `204`; validation `400`; forbidden
  `403`; missing resource or malformed ObjectID `404`; method not allowed `405`;
  duplicate email/membership and owner-removal conflicts `409`; email delivery
  failure `502`; internal `500`.
- `404` and `405` responses are JSON. `405` responses include the path's
  `Allow` header.
- `HEAD` responses carry headers and no body.
- The Lambda request ID is returned as `X-Request-Id`.
- CORS is handled by `middleware.CORS` using `CORS_ALLOWED_ORIGINS`, which
  defaults to `PUBLIC_BASE_URL`. A `*` entry reflects any non-null origin with
  credentials enabled and is intended for development only.

**Authentication uses a bearer JWT.** Protected routes read the
`Authorization: Bearer` header and trust its `sub` claim after verifying the
signature and expiry; no user lookup is performed for a valid token. The
`pico_auth` cookie is accepted as a fallback. There is no `?userId=` fallback.

**Authorization is declarative.** `internal/authz/resources/routes.yml` maps
each route key to a unit permission (`expenses.list`, `expenses.create`), and
`features.yml` grants those permissions through feature-scoped roles such as
`expense.editor`, `project.viewer`, and `member.admin`. The access token carries
the resolved feature roles; the owner is `["*"]`. `RequireOrgAccess` matches
`?orgId=` and accepts the request when any feature role in the token grants the
route permission. No membership lookup runs per request, so role changes take
effect when the access token is refreshed (at most 30 minutes).

Feature role semantics:

| Feature | viewer | editor | admin |
| --- | --- | --- | --- |
| `org` | read | — | read + update settings |
| `member` | list | — | list + add + update + remove |
| `project` | list + get | + create + update | + create + update |
| `expense` | list + summary + get | + create + update | + delete |
| `link` | list + get | + create + update | + delete |
| `analytics` | list + get + stats + bulk stats | + create + update | + delete |

A user may have different roles per feature in the same organization.

## Data model and indexes

```text
users
  _id, name, email (unique), passwordHash, emailVerified,
  emailVerifiedAt, verificationSentAt, createdAt, updatedAt

orgs
  _id, name, userId (owner), createdAt, updatedAt

memberships
  _id, orgId, userId, roles (feature -> role), createdAt
  unique (orgId, userId)

credentials
  _id, kind (share|api_key), orgId, resourceType, resourceId, projectId,
  scopes, name, tokenHash, createdBy, createdAt,
  expiresAt, revokedAt, lastUsedAt

projects
  _id, orgId, userId, name, currency, tags, createdAt, updatedAt

links
  _id, orgId, userId, slug (unique), url, title, tags,
  disabledAt, deletedAt, createdAt, updatedAt

link_clicks_hourly
  _id, orgId, linkId, hourStart, count, updatedAt
  unique (linkId, hourStart)

analytics_sources
  _id, orgId, name, description, key (unique), events,
  disabledAt, createdAt, updatedAt

analytics_captures_hourly
  _id, orgId, sourceId, event, hourStart, countryCode, device,
  isBot, referrerHost, count, updatedAt
  unique (sourceId, event, hourStart, countryCode, device, isBot, referrerHost)

expenses
  _id, orgId, userId, projectId, amount, currency, description,
  tags, spentAt, createdAt, updatedAt

media
  _id, orgId, userId, name, objectKey (unique), contentType, size,
  status (pending|ready|deleting), disposition, expiresAt, uploadStartedAt,
  pendingSize, tags, createdAt, updatedAt
```

`currency` belongs to the project and is copied into expenses when created.
`amount` is stored in minor units.

`_id` values are MongoDB ObjectIDs. References such as `orgId`, `userId`, and
`projectId` are stored as ObjectID hex strings.

Indexes are created by a command, not during Lambda startup:

```bash
# After configuring .env (see Local development):
make indexes
```

Run `make indexes` after configuring Atlas and before relying on unique email
or membership constraints. The command is idempotent.

## Layout

```text
.
├── AGENTS.md                      # Agent rules and definition of done
├── main.go                        # Lambda entrypoint
├── cmd/
│   ├── analytics/main.go          # One link and pixel analytics pass
│   ├── indexes/main.go            # Create MongoDB indexes
│   ├── media-cleanup/main.go      # One media expiry and cleanup pass
│   └── server/main.go             # Local development HTTP server
├── docs/
│   ├── architecture.md            # Request flow, boundaries, decisions
│   └── engineering-standards.md   # Clean code, DRY, modularity, testing
├── internal/
│   ├── analytics/                 # Pure log types, keys, and path parsing
│   │   └── bunny/                 # Bunny Logging API v2 client
│   ├── app/                       # Shared composition root
│   ├── cdn/                       # Bunny.net cache purge client
│   ├── controllers/               # HTTP request/response DTOs and controllers
│   ├── dao/                       # Persistence contracts
│   │   └── mongodb/               # MongoDB stores, indexes, client lifecycle
│   ├── email/                     # SMTP verification email delivery
│   ├── entities/                  # Domain records and sentinel errors
│   ├── httpx/                     # Shared JSON response helpers
│   ├── lambdahttp/                # Function URL <-> net/http adapter
│   ├── middleware/                # Request ID, logging, recovery, identity checks
│   ├── routes/                    # chi router, domain subrouters, 404/405
│   ├── services/                  # Business rules, bcrypt, service inputs
│   ├── storage/                   # S3-compatible media object storage
│   └── validation/                # Shared validation errors and pagination
├── test/                          # Tests mirroring the internal packages
├── events/function-url.json       # Sample event for sam local invoke
├── opencode.jsonc                 # Auto-loads docs for OpenCode sessions
├── sample.env                     # Local env template; copy to .env
├── template.yaml                  # API, scheduled analytics and media cleanup Lambdas
├── Makefile
└── samconfig.toml
```

### Authorization policy

| File | Purpose |
| --- | --- |
| `internal/authz/resources/routes.yml` | Route key → method, path, scope. The key path is the unit permission, for example `expenses.list` |
| `internal/authz/resources/features.yml` | Feature → role → unit permissions. Roles are `viewer`, `editor`, and `admin`; the token role is `<feature>.<role>` |

`scope` is `public` (no identity), `user` (identity only), or `org` (identity,
`?orgId=`, a feature role or share scope, and the route permission). The owner is not a declared
role: when an organization's `userId` matches the token subject, issuance writes
`["*"]`, which grants every defined permission. Policy files are embedded in the
binary and validated at startup; `test/routes` fails if a route and the policy
drift.

Access token claim shape:

```json
{
  "sub": "user-123",
  "orgs": {
    "org-personal": ["*"],
    "org-family": ["org.viewer", "project.viewer", "expense.viewer"],
    "org-office": ["org.viewer", "member.viewer", "project.editor", "expense.editor"]
  },
  "type": "access"
}
```

## Requirements

- Go 1.27+
- [SAM CLI](https://docs.aws.amazon.com/serverless-application-model/latest/developerguide/serverless-sam-cli-install.html)
- Docker (for `sam local invoke`)
- AWS credentials configured for deployment
- A MongoDB Atlas cluster

## MongoDB Atlas setup

1. Create a cluster (the free M0 tier is enough for development).
2. Create a database user with `readWrite` on the `picoservice` database. For
   integration tests, the user also needs access to the test database
   (`readWrite` on `picoservice_test` by default).
3. Add network access for your development machine. Public Lambda egress IPs
   are not static, so a production deployment should run the function in a VPC
   with a NAT gateway and a stable Elastic IP (or use PrivateLink) and allowlist
   that address. For development, `0.0.0.0/0` works but is not a production
   configuration. A VPC Lambda needs NAT to reach the public internet.
4. Copy the `mongodb+srv://...` connection string.
5. Create the indexes with `make indexes`.

The Lambda client is created once per instance and reused across invocations.
It caps the connection pool at 10 connections, so `Atlas connections ≈ Lambda
concurrency × 10`. Account for Atlas connection limits before raising reserved
concurrency.

## Local development

Copy the sample configuration, fill in your Atlas, SMTP, B2, and Bunny values,
create the indexes, then run the same router in a plain HTTP server:

```bash
cp sample.env .env   # default, or use dev.env / prod.env
# Edit the file: MONGODB_URI, JWT_SECRET, SMTP, MEDIA_S3_*, MEDIA_CDN_BASE_URL,
# BUNNY_API_KEY, and so on.

make indexes
make run
```

For environment-specific application files:

```bash
cp sample.env dev.env
cp sample.env prod.env
chmod 600 dev.env prod.env

make indexes APP_ENV=dev
make run APP_ENV=dev
make ship APP_ENV=prod
```

`APP_ENV=dev` selects `dev.env` and `dev.deploy.env`; `APP_ENV=prod` selects
`prod.env` and `prod.deploy.env`. With `APP_ENV` unset, `.env` and `deploy.env`
are used. The same selector works for `run`, `analytics`, `media-cleanup`,
`indexes`, `test-integration`, `invoke`, `ship`, and `url`.

Generate a local JWT secret with `openssl rand -hex 32`.

`make run`, `make indexes`, `make test-integration`, and `make invoke` load the
selected application env file automatically. `make deploy` intentionally does
not; pass deployment values explicitly. Exported environment variables still
work for commands that do not load an env file.

Use any SMTP server for development. For example, Mailpit listens on
`localhost:1025` and shows delivered mail at `http://localhost:8025`. With
Amazon SES, use the SES SMTP endpoint on port 587, verify the sender identity,
and verify recipients while the account is in the sandbox.

`.env` is ignored by git. Never commit connection strings, JWT secrets, or SMTP
passwords. `sample.env` contains placeholders only.

A minimal flow:

```bash
# Register a user. The response includes emailVerified:false.
curl -sS -X POST http://localhost:8080/users \
  -H 'Content-Type: application/json' \
  -d '{"name":"Ada","email":"ada@example.com","password":"correct horse"}'

# Open the verification link from Mailpit or your SMTP inbox. It opens the UI.
# The API equivalent is:
curl -sS -X POST http://localhost:8080/auth/verify-email \
  -H 'Content-Type: application/json' \
  -d '{"token":"TOKEN"}'

# Resend the verification email.
curl -sS -X POST http://localhost:8080/auth/verify-email/resend \
  -H 'Content-Type: application/json' \
  -d '{"email":"ada@example.com"}'

# Log in and keep the access token.
TOKEN=$(curl -sS -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"ada@example.com","password":"correct horse"}' |
  python3 -c 'import json,sys; print(json.load(sys.stdin)["accessToken"])')

# Create an org owned by that user.
curl -sS -X POST http://localhost:8080/orgs \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Acme"}'

# Create a project in the org.
curl -sS -X POST 'http://localhost:8080/projects?orgId=ORG_ID' \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Launch","currency":"USD","tags":["travel","food"]}'

# List projects matching any of the tags.
curl -sS 'http://localhost:8080/projects?orgId=ORG_ID&tags=travel,food' \
  -H "Authorization: Bearer $TOKEN"

# Record a debit (money out). Currency comes from the project.
curl -sS -X POST 'http://localhost:8080/expenses?orgId=ORG_ID' \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"projectId":"PROJECT_ID","type":"debit","amount":1299,"description":"Lunch","tags":["food"],"spentAt":"2026-01-02T12:30:00Z"}'

# Record a credit (money in).
curl -sS -X POST 'http://localhost:8080/expenses?orgId=ORG_ID' \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"projectId":"PROJECT_ID","type":"credit","amount":5000,"description":"Client payment","spentAt":"2026-01-03T09:00:00Z"}'

# List one project page.
curl -sS 'http://localhost:8080/expenses?orgId=ORG_ID&projectId=PROJECT_ID&tags=food,travel&from=2026-01-01T00%3A00%3A00Z&to=2026-01-31T23%3A59%3A59Z&limit=20&offset=0' \
  -H "Authorization: Bearer $TOKEN"

# Summarize the same filters by project and currency.
curl -sS 'http://localhost:8080/expenses/summary?orgId=ORG_ID&projectId=PROJECT_ID&tags=food,travel&from=2026-01-01T00%3A00%3A00Z&to=2026-01-31T23%3A59%3A59Z' \
  -H "Authorization: Bearer $TOKEN"
```

Set `PORT` to use a different port:

```bash
PORT=3000 make run
```

## Tests and checks

```bash
make check
```

`make check` verifies formatting with `gofmt`, runs `go vet`, and runs all
tests. Use `make test` to run tests only. Tests live under `test/`, mirroring
the `internal/` packages, and use only exported APIs.

The tests cover health routing, JSON 404/405 responses with per-route `Allow`
headers, request-ID propagation, panic recovery, query identity and membership
middleware, the user/org/membership/project/expense services and controllers,
email verification tokens and SMTP messages, and the MongoDB stores.

MongoDB integration tests skip unless a test URI is configured:

```bash
export MONGODB_TEST_URI='mongodb+srv://...'
make test-integration
```

The store integration test clears its collections in `MONGODB_TEST_DATABASE`
(default `picoservice_test`) before and after it runs. The ping integration test
uses the same database setting.

## Engineering standards

Project conventions are documented for both humans and agents:

- [`AGENTS.md`](AGENTS.md) — agent operating rules and definition of done
- [`docs/architecture.md`](docs/architecture.md) — request flow, package
  boundaries, decisions, and known debt
- [`docs/engineering-standards.md`](docs/engineering-standards.md) — clean code,
  DRY, modularity, testing, and HTTP conventions

OpenCode loads the detailed docs automatically through `opencode.jsonc`.

## Build and local Lambda invocation

```bash
make build
make invoke
```

`make invoke` requires Docker and loads the settings from `.env` (or the
current environment). It uses `events/function-url.json` and passes the values
to the local container as template parameters. `SMTP_USERNAME` and
`SMTP_PASSWORD` are optional. The template uses the selected
`MONGODB_DATABASE` through the `MongoDBDatabase` parameter.

## Deploy

```bash
make deploy
```

`make deploy` does not load `.env`. It requires `MONGODB_URI`,
`MONGODB_DATABASE`, `JWT_SECRET`, `PUBLIC_BASE_URL`, `EMAIL_FROM`,
`SMTP_ADDR`, `BUNNY_API_KEY`, `MEDIA_S3_ENDPOINT`, `MEDIA_S3_REGION`,
`MEDIA_S3_BUCKET`, `MEDIA_S3_KEY_ID`, `MEDIA_S3_APPLICATION_KEY`, and
`MEDIA_CDN_BASE_URL`. `SMTP_USERNAME` and `SMTP_PASSWORD` are optional but must
be set together. `CORS_ALLOWED_ORIGINS` is optional and defaults to
`PUBLIC_BASE_URL`. `SHORT_BASE_URL` is optional; when set it enables the custom
short-link origin. `BUNNY_PULL_ZONE_ID` is optional and enables the scheduled
link and pixel analytics Lambda; it also requires `SHORT_BASE_URL`.
`MongoDBURI`, `JwtSecret`, `SmtpUsername`, `SmtpPassword`, `BunnyApiKey`,
`MediaS3KeyId`, and `MediaS3ApplicationKey` are `NoEcho` parameters, so
CloudFormation masks them in stack descriptions. To deploy without the Makefile:

```bash
sam deploy --parameter-overrides \
  MongoDBURI='mongodb+srv://...' \
  MongoDBDatabase='picoservice-prod' \
  JwtSecret='...' \
  PublicBaseURL='https://example.com' \
  ShortBaseURL='https://link.uppixl.com' \
  BunnyApiKey='...' \
  BunnyPullZoneId='1234' \
  MediaS3Endpoint='https://s3.us-west-004.backblazeb2.com' \
  MediaS3Region='us-west-004' \
  MediaS3Bucket='pico-media' \
  MediaS3KeyId='...' \
  MediaS3ApplicationKey='...' \
  MediaCDNBaseURL='https://media.example.com' \
  CorsAllowedOrigins='https://example.com' \
  EmailFrom='noreply@example.com' \
  SmtpAddr='smtp.example.com:587' \
  SmtpUsername='...' \
  SmtpPassword='...'
```

`PUBLIC_BASE_URL` must be the public UI origin, for example
`https://app.example.com`. The API uses it to build verification links and as
the default CORS origin; it is not the Function URL.

### One-command deploy

The repository includes a wrapper for local deployments.

`deploy.env` holds **only AWS deployment settings**:

```bash
cp sample.deploy.env deploy.env   # first time only
chmod 600 deploy.env
# Fill in AWS_PROFILE or AWS keys, AWS_REGION, and STACK_NAME.
# Optionally set S3_BUCKET to a dedicated artifact bucket in the same region.
```

If `S3_BUCKET` is set, the script uses it and deploys with `--s3-bucket` plus
`--no-resolve-s3`, bypassing SAM's managed bucket. If the bucket does not exist,
the script creates it automatically in the stack region. The deploy user needs
`s3:CreateBucket` for the first run, plus `s3:PutObject`, `s3:GetObject`,
`s3:ListBucket`, and `s3:GetBucketLocation` on the bucket. Pre-create the bucket
and use `--no-create-bucket` if the user should not create buckets.

Application settings stay in `.env` (template: `sample.env`):

```bash
chmod 600 .env
# MONGODB_URI, MONGODB_DATABASE, JWT_SECRET, PUBLIC_BASE_URL,
# CORS_ALLOWED_ORIGINS, EMAIL_FROM, SMTP_ADDR, optional SMTP_USERNAME/SMTP_PASSWORD,
# BUNNY_API_KEY, MEDIA_S3_ENDPOINT, MEDIA_S3_REGION, MEDIA_S3_BUCKET,
# MEDIA_S3_KEY_ID, MEDIA_S3_APPLICATION_KEY, MEDIA_CDN_BASE_URL,
# optional SHORT_BASE_URL/BUNNY_PULL_ZONE_ID
```

Then deploy:

```bash
make ship
```

Or run `./scripts/deploy.sh` directly. The script:

- requires both env files to exist with mode `600`
- loads the selected application env file and deploy env file
- checks the required values
- requires `BUNNY_API_KEY` and the `MEDIA_S3_*` / `MEDIA_CDN_BASE_URL` values;
  `BUNNY_PULL_ZONE_ID` additionally requires `SHORT_BASE_URL`
- verifies AWS credentials with `aws sts get-caller-identity`
- uses a dedicated `S3_BUCKET` when configured, creating it if missing unless
  `--no-create-bucket` is passed
- passes `MongoDBDatabase` and all optional environment values explicitly,
  including empty values, so a deploy cannot silently retain or clear old
  Lambda environment values
- runs `sam build` and `sam deploy`; when `BUNNY_PULL_ZONE_ID` is set it also
  deploys the scheduled `AnalyticsFunction`; `MediaCleanupFunction` is always
  deployed
- verifies required Lambda environment keys and the selected database after
  deploying, without printing secret values; this requires
  `lambda:GetFunctionConfiguration`
- ensures MongoDB indexes unless `--skip-indexes` is passed
- checks `/ping` and `/ready`
- prints the Function URL and log command

Prefer `AWS_PROFILE` with credentials in `~/.aws`; raw
`AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY` are also supported in `deploy.env`.
Use `--yes` to skip the changeset confirmation, `--watch` to run
`sam sync --watch` after deploying, and `--no-create-bucket` to require a
pre-existing artifact bucket:

```bash
make ship ARGS='--yes'
make ship ARGS='--watch'
make ship ARGS='--no-create-bucket'
```

To keep deployment application values separate from local development, use
`APP_ENV`:

```bash
make ship APP_ENV=prod
```

That loads `prod.env` for application values and `prod.deploy.env` for AWS
settings. `APP_ENV_FILE` and `DEPLOY_ENV_FILE` still work as explicit
overrides.

Real `*.env` files are ignored and contain secrets. Application secrets stay in
the app env file and are never committed.

The one-command script already runs the index and health checks. For the manual
`make deploy` path, run the index command and retrieve the Function URL:

```bash
make indexes
make url
```

Then call the endpoints (the Function URL includes a trailing slash):

```bash
curl -i "$(make url)ping"
curl -i "$(make url)ready"
```

## Configuration

| Variable | Required | Description |
| --- | --- | --- |
| `MONGODB_URI` | yes | MongoDB Atlas connection string |
| `MONGODB_DATABASE` | yes | Database name; passed to CloudFormation as the `MongoDBDatabase` parameter |
| `JWT_SECRET` | yes | Signs email verification and access tokens; at least 32 bytes |
| `PUBLIC_BASE_URL` | yes | Frontend origin used in verification links and as the default CORS origin |
| `SHORT_BASE_URL` | no | Public short-link origin, for example `https://link.uppixl.com`; requires `BUNNY_API_KEY` |
| `BUNNY_API_KEY` | yes | Bunny.net API key used to purge cached short-link and media URLs and read log analytics |
| `BUNNY_PULL_ZONE_ID` | no | Bunny pull zone ID for the scheduled link and pixel analytics job; empty disables the job |
| `MEDIA_S3_ENDPOINT` | yes | S3-compatible endpoint for the private media bucket, for example `https://s3.us-west-004.backblazeb2.com` |
| `MEDIA_S3_REGION` | yes | Media bucket region, for example `us-west-004` |
| `MEDIA_S3_BUCKET` | yes | Private Backblaze B2 bucket for media objects |
| `MEDIA_S3_KEY_ID` | yes | Backblaze application key ID for the media bucket |
| `MEDIA_S3_APPLICATION_KEY` | yes | Backblaze application key for the media bucket |
| `MEDIA_CDN_BASE_URL` | yes | Public Bunny media origin, for example `https://media.example.com` |
| `CORS_ALLOWED_ORIGINS` | no | Comma-separated allowed browser origins; defaults to `PUBLIC_BASE_URL`; `*` allows all |
| `EMAIL_FROM` | yes | Sender address for verification email |
| `SMTP_ADDR` | yes | SMTP server address, `host:port` |
| `SMTP_USERNAME` | no | SMTP username; set with `SMTP_PASSWORD` |
| `SMTP_PASSWORD` | no | SMTP password; set with `SMTP_USERNAME` |
| `MONGODB_TEST_URI` | integration tests | Test-cluster connection string |
| `MONGODB_TEST_DATABASE` | no | Integration test database, default `picoservice_test` |
| `PORT` | no | Local server port, default `8080` |

AWS deployment settings live in `deploy.env` or `$(APP_ENV).deploy.env`
(templates: `sample.deploy.env`, `sample.dev.deploy.env`,
`sample.prod.deploy.env`): `AWS_PROFILE` or raw
`AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY`, `AWS_REGION`, optional
`AWS_DEFAULT_REGION` (the script derives it from `AWS_REGION` when omitted),
optional `S3_BUCKET` for a dedicated SAM artifact bucket (created automatically
on first deploy), and optional `STACK_NAME` (default `picoservice`). Application
settings never go in a deploy env file.

`make ship` loads the selected application env file (`APP_ENV=prod` uses
`prod.env`) and the selected deploy env file (`prod.deploy.env`). `make deploy`
reads explicit environment values only; local `make` targets use `.env` by
default. See `sample.env`.

- The Function URL is public (`AuthType: NONE`).
- CORS is handled by the application middleware and uses
  `CORS_ALLOWED_ORIGINS`, defaulting to `PUBLIC_BASE_URL`, with credentials
  enabled. `*` allows any non-null origin and is development-only.
- Invocation mode is `BUFFERED`.
- Lambda runs the `provided.al2023` runtime on `x86_64` with a 10 second
  timeout.
- Missing MongoDB configuration fails at startup instead of starting in a
  degraded state. An Atlas outage keeps `/ping` available and makes `/ready`
  return `503`.

To add a route, add any new domain fields to `internal/entities`, add the
request/response structs and controller method in `internal/controllers`, add
the service input and business logic in `internal/services`, add or extend the
DAO contract in `internal/dao` and its MongoDB implementation in
`internal/dao/mongodb`, then register the route in the matching domain
subrouter in `internal/routes` (`routes_users.go`, `routes_orgs.go`, and so
on). `internal/routes/router.go` mounts each subrouter under its prefix. Add
tests under `test/`, update the route contract in `README.md` and
`docs/architecture.md`, and add indexes in
`internal/dao/mongodb/indexes.go` if the route introduces a new query pattern.
