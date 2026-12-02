# Implementation Plan

This is the active implementation sequence. The
[bootstrap brief](creator-platform-codex-bootstrap.md) remains product and
architecture context, but its original numbered roadmap is historical.

Each checkbox below is one pull request. Every PR must introduce one primary
behavior, keep `main` runnable, state what is out of scope, and include the
smallest verification that would fail if the behavior broke.

Milestone IDs such as `M1.4` are stable plan references, not predicted GitHub
pull request numbers. Work inserted into a committed sequence takes a letter
suffix, such as `M1.2a`, so existing IDs keep their meaning.

Only the current milestone is committed. Before starting another milestone,
review its purpose, completion gate, assumptions, and PR breakdown with the
developer. Change the plan when completed work teaches us something new.

## Milestone 0: Runnable authenticated foundation - complete

The repository now has the smallest local system on which product behavior can
be built:

- [x] Repository conventions
- [x] Standalone Go API and gateway executables
- [x] Next.js web application
- [x] API and gateway health endpoints
- [x] Gateway reverse proxy and web health display
- [x] Docker Compose for the local system
- [x] PostgreSQL connectivity and Goose migrations
- [x] Internal users persisted in PostgreSQL
- [x] Clerk authentication mapped to internal users through `/me`
- [x] Pull request CI for Go tests, audits, and the web build

Completion evidence: a signed-in browser can reach the web app, traverse the
gateway, authenticate with the API, and map the Clerk identity to PostgreSQL.

## Milestone 1: Complete a local fake-publishing loop - complete

### Why this milestone

Mesh's central claim depends on one content object producing platform-specific
posts. Before paying the cost of social APIs or cloud infrastructure, we need to
prove that model through the full browser-to-database path. A deterministic
fake platform gives fast tests and removes OAuth, app review, quota, and outage
risk while the domain model is still changing.

Decision: the fake platform is kept permanently as test equipment, not removed
after M1. CI runs the whole publish path against it (M1.12), and background
publishing (M4 in the roadmap) uses it as a platform that can be made to fail
on demand.

### Completion gate

A signed-in creator can create content, attach one local media file, create and
select a fake platform account, publish synchronously, and see the saved post
status and deterministic external ID in the browser.

The completion gate passed on 2 December 2026. The production Next.js build was
run with a real Clerk development sign in and an isolated PostgreSQL database.
The manual browser flow uploaded a real five second MP4, created and selected a
fake account, published with a caption, showed the saved `published` post and
deterministic external ID, and showed the same result after a page reload.
The final UI gate saved `post_id: 285`, `status: "published"`, and
`external_post_id: "fake-post-374-472"`.

Observed checks included:

- A repeated publish returned `409` with `content is already published to this account`.
- An invalid video returned `415`, and a file over 100 MiB returned `413`; the
  content item remained visible with the upload failure message.
- The browser Publish control stayed enabled at 2,200 emoji code points and
  disabled at 2,201. The database boundary test separately accepted 2,200 and
  rejected 2,201 characters.
- Snapshot responses for accounts arriving after create and posts arriving
  after publish were tested, and the newest results were preserved during
  overlapping refreshes.
- A foreign creator received `404` for both `GET /content/{id}/posts` and
  `POST /content/{id}/publish`.
- The failed outcome UI was verified with a saved database fixture. Provider
  failure execution is covered by API tests; the live browser check used the
  saved fixture and did not claim a live fake provider failure.

The required `TestFakePublishPipelineAgainstPostgres` test runs in CI against
the database migrated by Goose and verifies the content, platform account, and
post rows saved by the real API route sequence.

### M1 technical review

The local content, platform account, and post model is proven by the complete
fake publishing loop. The one file per content item decision and synchronous
fake publishing remain intentionally small. Title versus caption semantics and
expectations from real creators have not been user researched, and real
provider latency has not been measured. Milestone 2 remains proposed; no
Milestone 2 work has started and its roadmap has not been treated as approved
product direction.

### M1.1: Persist content metadata

- [x] Add a Goose migration for `content` with an owner, title, and timestamps.
- Scope: schema, foreign key to `users`, and migration verification.
- Out of scope: HTTP routes, media fields, posts, and UI.
- Verify: migrate up on a clean database, enforce ownership and required title
  constraints, then migrate down.

### M1.2: Create and list owned content

- [x] Add authenticated `POST /content` and `GET /content` routes through the
  API, gateway, and web rewrite.
- Scope: non-empty title validation, current-user ownership, stable JSON, and
  user-scoped listing.
- Out of scope: update, delete, pagination, media, and UI.
- Verify: anonymous access is rejected, invalid input is rejected, a created
  record is returned, and one user cannot list another user's content.

### M1.2a: Run the database tests in CI

- [x] Add a PostgreSQL service and a migration step to the pull request
  workflow so the `DATABASE_URL` tests run instead of skipping.
- Why now: content ownership is the product's central promise, and every test
  that proves it currently skips in CI.
- Scope: one CI service container, applying Goose migrations before the Go
  tests, and passing `DATABASE_URL` to the API test job.
- Out of scope: new tests, test refactoring, coverage reporting, and any
  deployment concern.
- Verify: removing the creator scope from `GET /content` fails the workflow.

### M1.2b: List and create content in the web app

- [x] Add the smallest signed-in page that lists owned content and creates one
  item from a title.
- Why now: M1.3 through M1.8 otherwise land with no browser-verifiable
  behavior, and the title field is where a creator first meets the difference
  between a content item and a published post.
- Scope: native accessible form and list, signed-out, loading, empty, and error
  states, and removing the API health and account status readouts from the
  page.
- Out of scope: media, publishing, accounts, editing, deletion, pagination, and
  styling.
- Verify: web build passes, a signed-out visitor sees only sign-in, and a
  manual browser check creates an item that appears in the list.

### M1.3: Add local media metadata

- [x] Add nullable media metadata to `content` for one original file.
- Scope: original filename, MIME type, byte size, and local storage key.
- Out of scope: file transfer, multiple assets, thumbnails, and S3.
- Decision: one content item has exactly one media file. Revisit at the
  milestone review if creators publish platform-specific cuts of one creative.
- Verify: migrate existing content safely and enforce one valid metadata shape
  when a storage key is present.

### M1.4: Upload one local media file

- [x] Add authenticated `POST /content/{id}/media` for one owned content item.
- Scope: streaming multipart input to a configurable local directory, a fixed
  size limit, an explicit allowlist of supported MIME types, collision-safe
  storage keys, persisted metadata, gateway and web routing for content
  sub-paths, and a Docker volume for the media directory.
- Out of scope: downloads, resumable upload, transcoding, virus scanning, and
  cloud storage.
- Decision: rejected uploads return distinguishable messages naming the real
  size limit and the accepted types, so the web app can display them verbatim.
  The metadata update sets `updated_at`.
- Decision: type detection uses `http.DetectContentType`, which recognises MP4
  only when an `ftyp` brand contains `mp4`, and recognises WebM from four EBML
  bytes shared by every Matroska file. So a valid MP4 branded only `isom iso2
  avc1` is rejected with 415, and an audio-only `.mka` is accepted as WebM. A
  real container parser is a later milestone, not this one.
- Decision: `storage_key` is an opaque filename, not a secret. Any future
  download route authorises on content ID and owner, never on the key.
- Known gap: a process killed between writing the file and saving the metadata
  leaves an unreferenced file in the media directory. There is no reaper yet;
  the fix is a startup sweep of files absent from `content.storage_key`.
- Known gap: the reverse is also possible. If the database connection drops
  after the metadata commits but before the reply arrives, the handler deletes
  the file and the row points at nothing. With no replacement route that item
  stays at 409. Rare; revisit with media replacement.
- Known gap: Next.js buffers each upload passing through its proxy in memory,
  up to the 110mb limit, with no cap on concurrent uploads. Size the web
  container with this in mind.
- Verify: reject anonymous, oversized, unsupported, and foreign-user uploads;
  save one valid file and its metadata; retain it across an API container
  restart; remove a partially saved file when the database update fails.

### Review after M1.4

Before building on the first uploaded file, confirm the upload error messages
read clearly to somebody who is not the developer, and that keeping a content
item whose upload failed is understandable rather than confusing.

### M1.5: Persist platform accounts

- [x] Add a Goose migration for `platform_accounts` owned by a user.
- Purpose: give Mesh one owned destination record before account routes and
  publishing exist. The external account ID is the platform identity; the
  display name is only a readable label and is not an identity.
- Schema rules:
  - `platform_account_id BIGSERIAL PRIMARY KEY`, matching `content_id`.
  - `user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE`, with an
    index for owner listing.
  - `platform TEXT NOT NULL CHECK (platform = 'fake')`.
  - `external_account_id TEXT NOT NULL CHECK (external_account_id ~ '[^[:space:]]')`.
  - `display_name TEXT NOT NULL CHECK (display_name ~ '[^[:space:]]')`.
  - `created_at` and `updated_at`: `TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP`.
  - `UNIQUE (platform, external_account_id)` makes each destination belong to
    one Mesh user. Shared ownership is not supported yet.
- Scope: the schema contract and its database verification.
- Out of scope: OAuth credentials, tokens, HTTP routes, UI, real providers,
  and an automatic `updated_at` trigger.
- Decision: store `platform` as text with a check constraint, so supporting one
  more platform is a migration rather than a type change.
- Down migration deletes platform account data only; existing users and content
  remain.
- PR stack:
  1. Document these platform account rules.
  2. Add the schema and a minimal valid account smoke test.
  3. Verify migration compatibility with existing users and content.
  4. Verify valid account persistence and multiple destinations per user.
  5. Verify the user foreign key and delete cascade.
  6. Verify global platform and external identity uniqueness.
  7. Verify supported platforms and required nonblank values.
  8. Verify rollback and reapplication.
- Each PR runs the relevant checks, and M1.5 stays unchecked until all eight
  PRs are complete.

### M1.6: Create and list fake platform accounts

- [x] Add authenticated create and list routes for `fake` platform accounts.
- Scope: current-user ownership and deterministic local account data.
- Out of scope: real providers, OAuth, update, and delete.
- Decision: creating a test account stays a single action, because connecting a
  real provider is a redirect and never a data-entry form.
- Verify: anonymous access is rejected, duplicate accounts are rejected, and
  users cannot list each other's accounts.
- PR stack:
  1. **[x] Define the fake account API contract.** Document the create and
     list paths, request and response JSON, deterministic fake identity and
     label rules, repeat creation behavior, and error statuses. Ownership comes
     from the authenticated internal user. Creation remains one action with no
     account details form. No runtime behavior changes in this PR.
  2. **[x] Create an owned fake platform account.** Implement the authenticated
     create route using the existing schema and user lookup pattern. Include
     gateway routing and the web rewrite so the route is reachable through the
     local system. Verify persistence, anonymous rejection, duplicate rejection,
     and that a caller cannot choose another owner or a real provider.
  3. **[x] List the current creator's fake accounts.** Implement the authenticated
     list route, including gateway routing and the web rewrite. Return stable
     account JSON and an empty array when the creator has no accounts. Verify
     anonymous rejection, persistence across requests, isolation between users,
     and proxying through the gateway.
- Each route PR includes its API and gateway tests. Run the existing database
  tests and web build for the affected paths. The account creation and
  selection UI stays in M1.10.

#### M1.6 API contract

PR 1 defines the contract that the route PRs implement:

- Routes are `POST /platform-accounts` and `GET /platform-accounts` in the
  API, exposed as `POST /api/platform-accounts` and `GET /api/platform-accounts`
  through the gateway and web rewrite. Both handlers set
  `Cache-Control: private, no-store` on their responses.
- `POST /platform-accounts` takes no request body and accepts no caller supplied
  fields. The caller cannot choose the owner, platform, external identity, or
  label. A nonempty body is a `400` response with
  `{"error":"request body must be empty"}`.
- Creation resolves the Clerk subject to `users.id` through
  `users.clerk_user_id`, as content creation does. The generated row always has
  `platform: "fake"`, `external_account_id: "fake-user-{users.id}"`, and
  `display_name: "Fake Account {users.id}"`, where `{users.id}` is the decimal
  internal user ID. This gives each internal user one stable fake destination.
- A successful create returns `201` and this JSON shape, without `user_id`:

  ```json
  {
    "platform_account_id": 42,
    "platform": "fake",
    "external_account_id": "fake-user-7",
    "display_name": "Fake Account 7",
    "created_at": "2026-10-12T10:00:00Z",
    "updated_at": "2026-10-12T10:00:00Z"
  }
  ```

- Repeating the create request for the same internal user returns `409` with
  `{"error":"fake platform account already exists"}` and creates no row. A
  database uniqueness conflict for the deterministic identity maps to the same
  response.
- If the authenticated Clerk subject has no internal user row, create returns
  `409` with `{"error":"current user is not initialized"}`. The route does
  not create or update users.
- `GET /platform-accounts` returns `200` with a JSON array of the same account
  objects, limited to the authenticated internal user and ordered by
  `platform_account_id ASC`. No accounts, including an unmapped authenticated
  subject, returns `[]` rather than `null`.
- Missing or rejected authentication returns `401` using the existing
  authentication error format. Database failures return `500` with an
  `{"error":...}` object. Update, delete, account lookup by ID, OAuth, real
  providers, pagination, and request fields are outside this contract.

### M1.7: Persist platform-specific posts

- [x] Add a Goose migration for `posts` linking content to a platform account.
- Scope: owner-safe relationships, caption, status including `failed`, external
  post ID, failure reason, and timestamps.
- Schema rules:
  - `post_id BIGSERIAL PRIMARY KEY`.
  - `owner_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE`, indexed
    by `posts_owner_id_idx`, as every owner column is.
  - `content_id BIGINT NOT NULL` and `platform_account_id BIGINT NOT NULL`,
    indexed by `posts_content_id_idx` and `posts_platform_account_id_idx`.
  - `caption TEXT NOT NULL CHECK (char_length(caption) <= 2200)`. An empty
    caption is allowed.
  - `status TEXT NOT NULL CHECK (status IN ('published', 'failed'))`. These are
    the only states for now; background publishing (M4 in the
    [roadmap](roadmap-to-real-publishing.md)) adds in-progress states in a
    later migration.
  - `external_post_id TEXT` and `failure_reason TEXT`, both nullable.
  - `created_at` and `updated_at`: `TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP`.
  - Owner-safe composite foreign keys, both `ON DELETE CASCADE`:
    `(content_id, owner_id)` references `content (content_id, creator_id)`,
    and `(platform_account_id, owner_id)` references
    `platform_accounts (platform_account_id, user_id)`. Because both share
    `owner_id`, the database itself rejects a post whose content and account
    belong to different users.
  - The same migration first adds the unique constraints those keys reference:
    `content_content_id_creator_id_key UNIQUE (content_id, creator_id)` and
    `platform_accounts_platform_account_id_user_id_key UNIQUE (platform_account_id, user_id)`.
  - `posts_outcome_check`: a `published` post has an `external_post_id` that is
    not null and not blank, and a null `failure_reason`; a `failed` post has a
    `failure_reason` that is not null and not blank, and a null
    `external_post_id`. Not blank is M1.5's `~ '[^[:space:]]'` test. A CHECK
    passes when its expression is null, so that test is always paired with
    `IS NOT NULL`.
  - `posts_active_destination_key`: a unique index on
    `(content_id, platform_account_id) WHERE status <> 'failed'`. There is at
    most one non-failed post per content item and account, so a double click
    cannot post twice, but after a `failed` post the creator can publish to
    that account again.
- Deleting a user, content item, or platform account deletes its posts.
- Down migration drops `posts` and then the two new unique constraints;
  existing users, content, and platform accounts remain.
- Out of scope: a public post-creation route, scheduling, metrics, and retries.
- Verify:
  - Migrate up and down with existing users, content, and platform accounts,
    which stay unchanged. Down removes `posts` and both new unique constraints,
    and the migration then applies again.
  - Valid `published` and `failed` posts persist, and one content item can have
    multiple platform posts.
  - Relationships across different users are rejected: another user's content
    or platform account fails a composite foreign key.
  - A `published` post with a null `external_post_id` is rejected.
  - A `failed` post with a null `failure_reason` is rejected.
  - The checks also reject a blank external ID or failure reason, a
    `published` post with a failure reason, a `failed` post with an external
    ID, an unknown status, and a 2,201-character caption. A 2,200-character
    caption and an empty caption are accepted.
  - A second non-failed post for the same content and account is rejected. A
    `published` post after a `failed` one, and several `failed` posts for the
    same pair, are accepted.
  - Deleting the content item, the platform account, or the user deletes its
    posts.

### M1.8: Publish synchronously to the fake platform

- [x] Add authenticated `POST /content/{id}/publish` for one fake account.
- Scope: validate ownership and uploaded media, create one post, return a
  deterministic external ID, and persist `published` status.
- Out of scope: a generic provider interface, background jobs, retries,
  idempotency, scheduling, and real network calls.
- Decision: a failed publish saves a post with `failed` status, so the web app
  can state whether anything was posted.
- Verify: reject invalid ownership and missing media, prove one request creates
  the expected saved post and external ID, and prove a provider failure saves
  one `failed` post.

#### M1.8 API contract

The publish route implements this contract, and M1.8a returns the same post
JSON:

- The route is `POST /content/{contentID}/publish` in the API, exposed as
  `POST /api/content/{contentID}/publish` through the gateway and the existing
  `/api/content/:path*` web rewrite. The handler sets
  `Cache-Control: private, no-store` on every response it writes, as the M1.6
  handlers do. The 401s written by the shared authentication wrapper,
  `requireClerkAuthorization`, are unchanged.
- The request body is a JSON object, for example
  `{"platform_account_id": 3, "caption": "First upload"}`. Body checks run in
  this order:
  1. Malformed JSON, an empty body, a literal `null`, unknown fields, trailing
     data, wrong types, or a body over 64 KiB return `400` with
     `{"error":"invalid request body"}`. The limit leaves room for 2,200
     characters even when a client escapes every one as a `\uXXXX\uXXXX`
     surrogate pair.
  2. A missing `platform_account_id`, or one below 1, returns `400` with
     `{"error":"platform_account_id is required"}`.
  3. `caption` is an optional string that defaults to `""` and is not trimmed.
     More than 2,200 characters, counted as Unicode code points, returns `400`
     with `{"error":"caption must be at most 2200 characters"}`.
  4. A `caption` containing U+0000 returns `400` with
     `{"error":"caption must not contain null characters"}`. PostgreSQL cannot
     store that character, so it is rejected before the publisher is called.
- Fields are decoded with Go's `encoding/json`, exactly as `POST /content`
  does: a field set to `null` counts as absent, and keys match
  case-insensitively. So `"caption": null` means an empty caption, and
  `"platform_account_id": null` gets `platform_account_id is required`.
- Checks run in this order:
  1. Missing or rejected authentication returns `401` using the existing
     authentication error format.
  2. A content ID that is not a positive integer returns `400` with
     `{"error":"invalid content ID"}`.
  3. The body checks, in the order listed above.
  4. Content that is missing or not owned by the caller returns `404` with
     `{"error":"content not found"}`. That includes a signed-in caller with no
     `users` row, as in the media upload route; this route has no
     `current user is not initialized` 409.
  5. A platform account that is missing or not owned by the caller returns
     `404` with `{"error":"platform account not found"}`.
  6. Content with no media returns `409` with
     `{"error":"content has no media"}`.
  7. An existing non-failed post for this content and account returns `409`
     with `{"error":"content is already published to this account"}`. A
     `posts_active_destination_key` violation at insert maps to the same
     response.
- Publishing calls the fake publisher, a function passed into the handler
  constructor so tests can force a failure. The production fake always
  succeeds and returns the external ID
  `fake-post-{content_id}-{platform_account_id}`, such as `fake-post-5-3`.
- When the publisher succeeds, the post is inserted as `published` and the
  route returns `201` with the post JSON.
- When the publisher returns an error, the post is inserted as `failed` with
  `failure_reason` set to the error's text, or `publish failed` if that text is
  blank, and the route still returns `201` with the post JSON, whose `status`
  is `"failed"`. The request succeeded in recording an outcome; the web app
  reads `status`.
- Database errors return `500` with a short `{"error":...}` object.
- The post JSON has this shape and never includes `owner_id`:

  ```json
  {
    "post_id": 12,
    "content_id": 5,
    "platform_account_id": 3,
    "caption": "First upload",
    "status": "published",
    "external_post_id": "fake-post-5-3",
    "failure_reason": null,
    "created_at": "2026-12-01T10:00:00Z",
    "updated_at": "2026-12-01T10:00:00Z"
  }
  ```

  For a failed post, `external_post_id` is `null` and `failure_reason` is a
  string.
- Known gap: the duplicate check runs before the publisher call. Two
  simultaneous requests can both call the publisher; one then loses at insert
  and gets the `409`. That is harmless for the fake. Background publishing (M4
  in the roadmap) fixes it for real platforms by saving the post before
  calling the platform.

### M1.8a: List a content item's posts

- [x] Add authenticated `GET /content/{id}/posts` through the API and gateway.
- Why now: a saved publish result must survive a page reload, and background
  publishing (M4 in the roadmap) will poll this route.
- Scope: ownership and the post JSON from the M1.8 API contract, in `post_id`
  order and including failed posts.
- Contract:
  - Exposed as `GET /api/content/{contentID}/posts` through the gateway and the
    existing `/api/content/:path*` web rewrite. The handler sets
    `Cache-Control: private, no-store` on every response it writes; the
    authentication wrapper's 401s are unchanged.
  - Missing or rejected authentication returns `401` using the existing
    authentication error format. A content ID that is not a positive integer
    returns `400` with `{"error":"invalid content ID"}`.
  - Content that is missing or not owned by the caller, including a signed-in
    caller with no `users` row, returns `404` with
    `{"error":"content not found"}`.
  - Otherwise the route returns `200` with a JSON array of post objects,
    ordered by `post_id` ascending and including failed posts. A content item
    with no posts returns `[]`, never `null`.
  - Database errors return `500` with a short `{"error":...}` object.
- Out of scope: UI and pagination.
- Verify: reject anonymous access, an invalid content ID, and another user's
  content; return `[]` when there are no posts; return a `failed` and a
  `published` post in `post_id` order with the exact fields; and never show one
  user's posts to another.

### M1.9: Attach one media file in the web app

- [x] Extend the M1.2b page so a title and one media file are submitted
  together.
- Scope: create content, upload its file, and show success or a useful error.
- Out of scope: editing, deletion, drag and drop, progress bars, and styling
  beyond accessible native controls.
- Decision: a content item whose upload fails is kept, and the page says the
  file did not upload rather than hiding the item.
- Known gap: the Next.js proxy buffers the upload body before the API checks
  Clerk authentication, so a long transfer can outlast the token lifetime. The
  local M1 uploads are fast and pass; fix this before remote platform rollout.
- Verify: web build passes and a manual browser check creates a database record
  with a saved local file.

### M1.10: Create and select a fake account in the web app

- [x] Add a small account section that creates and lists fake accounts.
- Scope: accessible native controls and selection of one owned account.
- Out of scope: real provider branding, OAuth, account settings, and deletion.
- Verify: web build passes and a manual browser check creates and selects a
  persisted fake account.

### M1.11: Publish and display the fake result

- [x] Add a caption and publish action for uploaded content and the selected
  fake account.
- Scope: call the publish route and display each saved post's account, status,
  and external ID, or its failure reason when it failed, as labelled fields, so
  later provider states need no redesign. On page load, read the posts of each
  item that has media through M1.8a, so results survive a reload, and refresh
  an item's posts after publishing it.
- Decision: the caption field counts characters as Unicode code points
  (`[...caption].length`), the same way the API does, and Publish is disabled
  over 2,200. It does not use `maxLength`, which counts UTF-16 units, so an
  emoji would count twice.
- Out of scope: scheduling, retries, optimistic updates, metrics, and a general
  dashboard.
- Verify: web build passes and one browser flow completes the milestone gate.

### M1.12: Pipeline smoke test (required)

- [x] Add one Go test that walks the whole fake publish path through the API
  router. It uses the database that CI has already migrated with goose, found
  through `DATABASE_URL`, and does not run migrations itself.
- Why now: it needs only the API routes, so it lands right after M1.8a, before
  the web screens in M1.9 to M1.11.
- Scope: `TestFakePublishPipelineAgainstPostgres` in
  `apps/api/pipeline_smoke_test.go`. Through the real `newRouter` routes it
  creates content, uploads a small MP4, creates the fake account, publishes,
  and reads the posts back, then queries the database directly for the exact
  rows saved in `content`, `platform_accounts`, and `posts`. It needs
  `DATABASE_URL`, so it runs in the existing CI job, and it inserts its user
  row directly, as other tests do, because `/me` calls Clerk.
- Decision: the test authenticates the way the existing route tests do. It
  injects session claims with `clerk.ContextWithSessionClaims` and sends no
  `Authorization` header, so the Clerk middleware passes each request through
  the real `newRouter` to a handler that finds the injected claims. No
  production code changes.
- Out of scope: browser tests and new product behavior. A Playwright browser
  test comes later, once Clerk test keys are stored as CI secrets.
- Verify: the test runs in CI instead of skipping, and it fails if any step of
  the path breaks.

### Milestone review before M2

Discuss whether `content`, `platform_accounts`, and `posts` express the real
product clearly; whether synchronous publishing is still sufficient; and what
the fake loop revealed before freezing an abstraction for a real provider.

Answer before starting M2:

- Does a creator treat the title and the caption as different things without
  being told twice?
- Does one content item ever need more than one media file?
- Is a content item without media confusing enough that media should be
  required at creation?
- Does a creator return to a published content item, or is publishing terminal?
- Is synchronous publishing still tolerable at realistic file sizes?

## Milestone 2: Publish one real video to YouTube - proposed

Note: the proposal in
[roadmap-to-real-publishing.md](roadmap-to-real-publishing.md) replaces
Milestones 2 and 3, to be confirmed at the M1 milestone review.

### Why this milestone

The fake loop proves our own system, but not the assumptions imposed by a real
platform. YouTube is the first external constraint: OAuth, token lifecycle,
upload semantics, quotas, and processing states. One provider is enough to
learn those constraints without inventing a premature cross-platform model.

### Completion gate

A signed-in creator can connect one YouTube channel, publish one uploaded video
through Mesh, and open the resulting video on YouTube. Credentials are not
stored in plaintext.

### M2.1: Store encrypted provider credentials

- [ ] Extend platform accounts with encrypted access and refresh credentials
  and expiry metadata.
- Scope: application-managed encryption using a required local key, narrow
  helpers, and schema changes that never return secrets in JSON.
- Out of scope: AWS Secrets Manager, key rotation, and multiple key versions.
- Verify: ciphertext differs from plaintext, decrypts correctly, and malformed
  or wrong-key ciphertext fails closed.

### M2.2: Complete the YouTube OAuth backend flow

- [ ] Add an authenticated start route and provider callback using Google's
  current OAuth requirements.
- Scope: signed single-use state bound to the initiating internal user,
  least-required scopes, channel identity lookup, encrypted token persistence,
  and mocked HTTP tests.
- Out of scope: publishing, metrics, multiple channels, and account deletion.
- Verify: reject invalid state and provider errors, then persist one mocked
  connected channel without exposing tokens.

### M2.3: Connect and display a YouTube channel in the web app

- [ ] Add a YouTube connect action and show the connected channel.
- Scope: redirect through the backend OAuth flow and render connection status.
- Out of scope: publishing controls, disconnect, channel switching, and visual
  polish.
- Verify: web build passes and a manual OAuth check returns to Mesh with the
  connected channel visible.

### M2.4: Introduce the provider publishing boundary

- [ ] Extract only the behavior shared by the working fake publisher and the
  required YouTube publisher.
- Scope: the smallest interface needed to publish existing content and return
  an external ID and status.
- Out of scope: authorize, metrics, scheduling, and a universal platform model.
- Verify: existing fake-publishing tests pass through the new boundary without
  changing observable behavior.

### M2.5: Upload a video with the YouTube client

- [ ] Implement the YouTube publisher against mocked HTTP responses.
- Scope: token refresh when required, upload request construction, provider
  error mapping, and external video ID capture.
- Out of scope: wiring the public route, retries, resumable recovery, metrics,
  and background jobs.
- Verify: mocked success, expired-token refresh, and provider failure paths.

### M2.6: Publish through the existing route to YouTube

- [ ] Select the connected YouTube account in the current publish flow and
  persist its real external ID and status.
- Scope: provider selection, synchronous execution, saved result, and a link to
  the native video.
- Out of scope: processing polling, retries, scheduling, and metrics.
- Verify: automated boundary tests pass and one manual upload appears on the
  connected YouTube channel.

### Milestone review before M3

Discuss upload latency, processing states, quota use, token refresh, failure
handling, and whether synchronous publishing is still the smallest reliable
design. Do not add a queue only because the long-term brief mentions one.

## Milestone 3: Show the outcome of published content - proposed

### Why this milestone

Publishing alone makes Mesh a scheduler. Returning performance data and tying
it to the original content object starts testing the creator-intelligence
thesis. We begin with one provider and observed metrics before designing
cross-platform normalization.

### Completion gate

A creator can return to a published content item and see its current YouTube
views, likes, comments, publication time, and last refresh time.

### M3.1: Persist YouTube metric snapshots

- [ ] Add a migration for timestamped metrics attached to a post.
- Scope: the metrics YouTube actually returns for the published video and a
  collected timestamp.
- Out of scope: cross-platform names, aggregates, retention policy, and UI.
- Verify: migrate up and down and save multiple snapshots for one post.

### M3.2: Refresh metrics for one YouTube post

- [ ] Add an authenticated refresh action that fetches and saves current
  metrics for one owned YouTube post.
- Scope: ownership, token refresh, provider errors, and one saved snapshot.
- Out of scope: scheduled polling, bulk refresh, queues, and webhooks.
- Verify: reject foreign posts and save a mocked provider response exactly once
  per request.

### M3.3: Read content with posts and latest metrics

- [ ] Add an authenticated content-detail response containing its posts and
  each post's latest metric snapshot.
- Scope: one content item, ownership, stable JSON, and latest-snapshot query.
- Out of scope: totals, recommendations, pagination, and cross-platform
  normalization.
- Verify: return the newest snapshot and never expose another user's content.

### M3.4: Display a content performance page

- [ ] Add a page showing content, its YouTube post, latest metrics, and a manual
  refresh action.
- Scope: accessible loading, empty, success, and error states.
- Out of scope: charts, automatic polling, comparisons, and recommendations.
- Verify: web build passes and a manual browser check displays refreshed known
  metrics.

### Milestone review before deployment or a second platform

Discuss whether the data is useful to a creator, which metric definitions need
preserving, and whether the next learning goal is beta deployment or a second
platform. That choice should be based on product need, not roadmap order.

## Conditional milestone: Deploy a beta

Choose this only when another person needs reliable access outside the local
machine. At that point, create a dedicated milestone plan that splits storage,
secrets, database, images, networking, compute, routing, migrations, and
rollback into independently reviewable PRs. Do not create AWS resources before
that trigger exists.

Completion gate: an invited creator can use the proven local behavior in a
recoverable hosted environment without developers handling production secrets
or data manually.

## Conditional milestone: Prove cross-platform comparison

Choose this after the YouTube feedback loop works and a second provider is
selected from current API access and creator demand. Split connection,
publishing, metrics, comparison API, and comparison UI into separate PRs.

Completion gate: one content object maps to posts on two platforms and the
creator can compare clearly defined metrics without losing platform-specific
meaning.

## Conditional milestone: Earn publishing reliability

Choose this only after observed failures show that synchronous requests are not
reliable enough. Plan idempotency before retries, then split queue
infrastructure, worker execution, retry policy, dead-letter handling, and
status UI into separate PRs.

Completion gate: retrying a failed publish cannot create a duplicate external
post, and terminal failures are visible and recoverable.

## Later, only when justified

- Scheduling
- More platform integrations
- Automated metric collection
- Creator baselines and recommendations
- Sponsorship, attribution, and revenue reporting
- Controlled API or MCP access for authorized agents
- Advanced observability
- Video processing and derived media
