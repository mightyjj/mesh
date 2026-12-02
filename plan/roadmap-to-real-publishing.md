# Mesh roadmap: real posts on YouTube, TikTok and Instagram

Status: proposed. Only the current milestone is committed; each later milestone is reviewed with the developer before it starts (see [implementation-checklist.md](implementation-checklist.md)).

> Written 1 Dec 2026 against `main` at PR #45. Platform rules were checked against the official developer docs on that date (see Sources). They change often, so re-check section 3 before starting each milestone.
>
> This continues `plan/implementation-checklist.md` and follows its conventions. Each checkbox is one pull request. `main` stays runnable after every PR. Every PR carries the smallest test that would fail if its behaviour broke.

**Contents:** 1 Goal · 2 Starting point · 3 What each platform needs · 4 Order at a glance · M1–M7 · Gate 1 · Testing across all milestones · Risks · After the goal · Sources

---

## 1. Goal

A **working product** means a creator can:

1. Sign in to Mesh.
2. Connect a YouTube channel, a TikTok account and an Instagram professional account.
3. Upload one real video, once.
4. Pick accounts, set the caption and settings per platform, and press Publish once.
5. Watch each post go from processing to published, or to failed with a reason they can act on.
6. Open the live post on each platform from Mesh.

We get there through two gates, because every platform holds back full API access until it has reviewed the app:

| | Gate 1: works on our own test accounts | Gate 2: works for any creator |
|---|---|---|
| **YouTube** | Videos on our test channels. While the Google app is in "Testing": at most 100 test users, and connections expire after 7 days | Google OAuth verification passed: no "unverified app" warning, no 100-user cap, no 7-day expiry |
| **TikTok** | Posts arrive **private ("Only me")** and the posting account must be private. Sandbox first, then an unaudited client (max 5 creators per 24 h) | App review and the Direct Post audit passed, so posts can be public |
| **Instagram** | Public Reels, but only on accounts added to the app as testers | Business Verification and App Review (Advanced Access) passed |
| **Where it runs** | Laptop plus an HTTPS tunnel | Hosted on our own domain |

Gate 1 proves the product works. Gate 2 lets anyone use it. Gate 1 has to come first because every platform review asks for a demo of the working integration.

---

## 2. Starting point

| Needed for the goal | Today |
|---|---|
| Sign in | ✅ Clerk, mapped to an internal user |
| Content with one video file | ✅ API only (MP4/WebM up to 100 MiB, stored in a Docker volume). ❌ No upload in the UI |
| Destination accounts | ✅ One fake account per user, API only |
| Posts (one per content × account) | ❌ |
| Publishing, even to the fake platform | ❌ |
| OAuth to a real platform; encrypted tokens | ❌ |
| Public HTTPS address | ❌ Localhost only. The API only accepts logins issued for `http://localhost:3000` |
| Knowing a video's duration, size and codecs | ❌ Only the first 512 bytes are sniffed |
| Background work and status polling | ❌ |
| Homepage, privacy policy, terms | ❌ |
| Developer apps at Google, TikTok, Meta | ❌ (assumed; tick it off if they already exist) |
| Hosting | ❌ |

---

## 3. What each platform needs (as of 1 Dec 2026)

| | YouTube | TikTok | Instagram |
|---|---|---|---|
| **Login** | Google OAuth 2.0 (web client) | Login Kit for Web | Business Login for Instagram |
| **Scopes** | `youtube.upload`, plus `youtube.readonly` to read the channel ID and name | `user.info.basic`, `video.publish` (`video.upload` for the drafts route) | `instagram_business_basic`, `instagram_business_content_publish` (Meta's own pages also spell it `…_publishing`; check the dashboard) |
| **Redirect URI** | `http://localhost` allowed | **HTTPS only**, absolute, no query string, max 10 | Must exactly match a registered URI. Plan for HTTPS |
| **Getting the video there** | We push the bytes (resumable upload) | We push the bytes (`FILE_UPLOAD`, chunked) | **Instagram downloads it from a public URL.** Resumable upload is only offered to apps using Facebook Login |
| **Asynchronous?** | Upload returns the video ID; processing continues afterwards | Yes: poll the `publish_id` until `PUBLISH_COMPLETE` or `FAILED` | Yes: poll the container until `FINISHED`, then publish it |
| **Before review** | Current docs say uploads are **not** forced private any more (older docs said they were; the M3 test confirms). Testing mode: 100 test users, 7-day tokens | `SELF_ONLY` posts only; the account must be private; max 5 creators per 24 h. Sandbox: max 10 target users | Only accounts with a role on the app |
| **Limits** | 100 uploads/day per project (`videos.insert` has its own quota bucket) | Init 6/min, status 30/min per user; about 15 posts/day per creator across all apps | 50 posts per 24 h per account (the live `content_publishing_limit` says 50; one page says 100); 400 containers per 24 h |
| **Video** | Any `video/*`, up to 256 GB | MP4/WebM/MOV; H.264/H.265/VP8/VP9; 23–60 fps; 360–4096 px per side; up to 10 min (creator-specific); up to 4 GB | MP4/MOV with the moov atom first and no edit lists; H.264/HEVC + AAC; 23–60 fps; max 1920 px wide; 3 s–15 min; max 300 MB; 9:16 recommended |
| **Tokens** | Access token 1 h plus a refresh token | Short-lived access token plus a refresh token that **rotates on every refresh** | Long-lived token lasts 60 days; refreshable after 24 h; dead if not refreshed within 60 days |
| **For Gate 2** | Sensitive-scope verification: homepage and privacy policy on a verified domain, a justification per scope, a demo video. "Up to 10 days", though Google says it can take longer | App review (a real website with visible ToS and privacy links, demo videos, scope justifications; several days to two weeks), then the Content Posting API audit | Business Verification, then App Review: a screencast per permission, an app Meta can test from outside, and at least one successful API call per permission |

---

## 4. Order at a glance

```
BUILD (one after another)                         ACCESS TRACK (paperwork, alongside)
───────────────────────────────────────────────   ──────────────────────────────────────────────────
M1  Finish the fake publish loop                  Domain; Google / TikTok / Meta developer apps;
                                                  test accounts; START Meta Business Verification
M2  Ready for real platforms                      Homepage + privacy + terms live on the domain
    (HTTPS, video checks, media links, pages)
M3  YouTube end-to-end ............ Gate 1 YT     Demo video → Google sensitive-scope verification
M4  Background publishing + many accounts
M5  TikTok end-to-end ............. Gate 1 TT     Sandbox demo → TikTok app review → Direct Post audit
M6  Instagram end-to-end .......... Gate 1 IG     First API calls + screencasts for Meta App Review
════ GATE 1: one upload → all three platforms, on our own test accounts ════
M7  Public beta: hosting + reviews                Submit Meta App Review (it needs the hosted app)
════ GATE 2: any creator ════
```

**Why this order**
- **M1 comes first.** Every platform needs the posts model and a publish screen, and the fake platform stays our test harness for everything after.
- **YouTube goes before the others.** It's the easiest real platform: localhost redirects work, no public file URL is needed, and uploads aren't forced private.
- **Background publishing goes before TikTok and Instagram.** Both are asynchronous by design, so we poll them for minutes. M3's real upload times supply the evidence the repo's "earn complexity" rule asks for.
- **TikTok goes before Instagram.** TikTok's two-step approval (app review, then audit) is the longest wait, so it should start first. Instagram's App Review needs the hosted app anyway.
- **Hosting comes last.** The existing plan deploys only when "another person needs reliable access". Platform reviewers and the first outside creators are exactly that.

**How this changes `implementation-checklist.md`**
- The old M2 (YouTube) becomes M3, with a new M2 (groundwork) in front of it. Its steps are kept; old IDs are noted next to them.
- The old M3 (YouTube metrics) moves to after the goal.
- Part of "Earn publishing reliability" (worker, retries, no duplicate posts) moves forward into M4, because TikTok and Instagram require it.
- "Deploy a beta" becomes M7, because the platform reviews require a hosted app.

**A pattern every new route follows:** the API handler, the gateway allowlist entry, the Next.js rewrite, and a gateway proxy test. Public routes (media links, Meta callbacks) must skip the Clerk check on purpose.

---

## M1: Finish the fake publishing loop (current milestone)

**Goal:** In the browser, a creator uploads a video, picks a fake account, writes a caption, publishes, and sees the saved status and external ID.

**Decision (1 Dec 2026):** the fake platform is kept for good as test equipment, not thrown away after M1. Most of M1 (posts, the publish route, the screens) is needed for real platforms anyway; the fake-specific part is a few lines. It earns its place as the stand-in that lets CI run the whole pipeline after every schema change, as the platform M4 can make fail on demand, and as a post-deploy check in M7. Keep it simple on purpose: a fixed result plus the scripted failure modes M4 needs.

**What's missing**
- There is no `posts` table linking content to an account.
- There is no publish route and no way to read posts back.
- The web page can't upload a file, create or pick an account, or publish.

**What's needed** (already in the checklist; ➕ marks additions)
- [ ] **M1.7 Posts table.** Columns: `post_id`, `owner_id`, `content_id`, `platform_account_id`, `caption`, `status` (`published` or `failed`), `external_post_id`, ➕ `failure_reason`, and timestamps.
  - Make cross-user posts impossible in the database itself. Add `UNIQUE (content_id, creator_id)` on `content` and `UNIQUE (platform_account_id, user_id)` on `platform_accounts`. Then add composite foreign keys from `posts (content_id, owner_id)` and `posts (platform_account_id, owner_id)`.
  - ➕ A partial unique index on `(content_id, platform_account_id) WHERE status <> 'failed'`. A double-click can't post twice, but a failed post can be retried.
- [ ] **M1.8 Publish route.** `POST /content/{id}/publish` with `{platform_account_id, caption}`. It checks ownership and that media exists, calls the fake publisher, and saves the post with a deterministic external ID, `fake-post-{content_id}-{platform_account_id}`. Pass the publisher in as a function so tests can make it fail.
- [ ] ➕ **M1.8a Read posts back.** `GET /content/{id}/posts`, so status survives a page reload. M4 will poll this route.
- [ ] **M1.9 Upload in the UI.** Title and file in one form. Show the API's 413 and 415 messages as they are. If the upload fails, keep the item and say so.
- [ ] **M1.10 Fake account in the UI.** Create it, list it, select it.
- [ ] **M1.11 Publish in the UI.** Caption, then Publish, then the status and external ID as labelled fields.
- [ ] ➕ **M1.12 Pipeline smoke test (required).** One Go test that runs against a freshly migrated database and walks the whole path through the API router: create content → upload a small MP4 → create the fake account → publish → read the posts back. It checks the exact rows saved. It runs in the existing CI job, so every future migration has to keep the pipeline working. A browser-level Playwright test can follow later; it needs Clerk test keys stored as CI secrets.

**How we test it**
- **Migration:**
  - Up/down on a clean database and with existing rows.
  - A post whose content and account belong to different users is rejected.
  - A second active post for the same content and account is rejected; a new one after a `failed` post is allowed.
- **API, against Postgres:**
  - Anonymous → 401. Someone else's content or account → 404. Content with no media → 409.
  - Success → exactly one `published` row. Forced failure → exactly one `failed` row with a reason.
  - Publishing the same thing again → 409.
- **Gateway and build:** the gateway forwards the new routes, and the web build passes.
- **Manual:** the existing M1 completion gate, in a browser, with a 5-second MP4.

**Done when:** the existing M1 completion gate passes and the M1 milestone review has been held (title vs caption, one file per item, sync vs async).

---

## M2: Ready for real platforms

**Goal:** Mesh runs at a stable HTTPS address, knows what's inside each video, can give a platform a short-lived link to a file, and has the public pages every review asks for.

**What's missing**
- TikTok only accepts HTTPS redirect URIs. Instagram must download the video from a public URL. Every review needs a public website. Today everything is `http://localhost`.
- The API rejects any login token not issued for `http://localhost:3000`, because it's hard-coded in `apps/api/main.go`.
- Only 512 bytes are sniffed, so Mesh can't warn "Instagram will reject this" before Publish. WebM passes today even though Instagram can't take it, and some valid MP4s fail (the known gap from M1.4).
- There's no way to show the stored video (TikTok requires a preview) or to hand a platform a link to it.
- There's no homepage, privacy policy or terms, and no developer apps or test accounts.

**What's needed**
- [ ] **M2.1 Config instead of constants.** Replace the hard-coded authorized party with `APP_ORIGINS` (comma-separated, default `http://localhost:3000`). Read every provider's base URL from config as well, so tests can point at fakes.
- [ ] **M2.2 A stable HTTPS dev address.** A named tunnel to the web container (Cloudflare Tunnel on our domain, or an ngrok static domain), documented in the README. This becomes the OAuth redirect host for all three platforms. Confirm that Clerk sign-in works on it.
- [ ] **M2.3 Probe and tidy every upload.** Add `ffmpeg`/`ffprobe` to the API image. After each upload, remux with stream copy (no re-encode) so the moov atom comes first and edit lists are dropped.
  - Store `duration_ms`, `width`, `height`, `fps`, `video_codec` and `audio_codec`. Replace the sniffing allowlist with the probe result.
  - Decision: accept MP4/MOV with H.264/HEVC video and AAC audio (or no audio), which all three platforms take. Drop WebM: Instagram can't take it, and transcoding is out of scope.
  - Run ffmpeg with a timeout and only on our own file paths, because it parses untrusted input.
- [ ] **M2.4 Per-platform eligibility.** A pure function, `eligible(probe, platform) → ok or reasons`, that applies the section 3 rules (duration, fps, dimensions, size). Return the result with each content item so the UI can grey out a platform and explain why, for example "Instagram needs ≤ 1920 px wide; this video is 4K".
- [ ] **M2.5 Short-lived media links.**
  - `POST /content/{id}/media-url` checks ownership. It returns a URL with an HMAC-signed token (key `MEDIA_LINK_KEY`) that expires within an hour.
  - `GET /media/{token}` streams the file with Range support (`http.ServeContent`) and needs no login.
  - Used for the in-app preview and for Instagram's `video_url`. M7 swaps it for S3 presigned URLs without changing its callers.
  - This keeps the M1.4 decision: access is authorised on content and owner, at the moment the link is signed.
- [ ] **M2.6 Public pages.** A real homepage that explains Mesh (TikTok rejects a bare login or placeholder page), plus `/privacy`, `/terms` and `/data-deletion`. The policy links must be visible without opening a menu.
  - Host them somewhere always on, under our domain. A static host is enough; reviewers won't wait for a laptop.
  - The privacy policy says what we store (identity, videos, platform tokens), why, for how long, and how to delete it.
  - It also links YouTube's Terms of Service and Google's Privacy Policy, as the YouTube API Services policies require.
- [ ] **M2.7 Developer apps and test accounts.** This step has no code. Record the steps and IDs, but never secrets, in `docs/platforms.md`.
  - **Google:** a Cloud project with the YouTube Data API v3 enabled, an OAuth consent screen (External, Testing) listing our test users, and a web client with the localhost and tunnel redirect URIs.
  - **TikTok:** a developer app with Login Kit and the Content Posting API (Direct Post on), a sandbox with our test accounts as target users, and the tunnel redirect URI.
    - If the portal asks to verify a URL property, verify our domain. TikTok requires this for `PULL_FROM_URL`; Mesh uses `FILE_UPLOAD`.
  - **Meta:**
    - An app with Instagram "API setup with Instagram login" and the redirect URI.
    - Our professional test accounts added as Instagram testers; each must accept the invite.
    - The deauthorize and data-deletion callback URLs.
  - **Start Meta Business Verification now.** Community reports describe it sitting in review for more than 10 days, and Advanced Access can't be requested until it's done.
  - Client IDs and secrets go in `.env` only. Add placeholders for them to `.env.example`.

**How we test it**
- **Unit tests:**
  - A login token for the tunnel origin is accepted only when that origin is configured.
  - Eligibility has a table test per rule: a 2 s clip → Instagram blocked; 4K width → Instagram blocked; 1080×1920 H.264/AAC 30 s → all three allowed.
  - Media links: a valid token works; an expired or tampered token fails; a token signed for content A can't fetch content B.
- **Integration:** run the fixture set from `testdata/` (see "Test videos" below).
  - Probe values are stored.
  - The moov-at-end file comes out moov-first.
  - WebM gets a clear 415.
  - A Range request returns 206 with the right bytes.
- **CI:** install ffmpeg in the workflow.
- **Manual:**
  - On a phone using mobile data, open the tunnel URL, sign in, upload, and play the preview.
  - Open `/privacy` and `/terms` while logged out.
  - Check that each developer console lists our test accounts.

**Done when:**
- A phone outside our network can use Mesh over HTTPS.
- Every upload shows which platforms it can go to.
- The legal pages are public.
- The developer apps and test accounts exist.
- Business Verification has been submitted.

---

## M3: YouTube end-to-end (first real platform)

**Goal:** A creator connects a YouTube channel and publishes an uploaded video to it from Mesh.

**What's missing:** encrypted token storage, the OAuth connect flow, a real uploader, YouTube's post settings, and choosing the publisher by platform.

**What's needed**
- [ ] **M3.1 Encrypted credentials** (old M2.1).
  - Add encrypted access and refresh tokens, `token_expires_at`, `scopes` and `needs_reconnect` to `platform_accounts`.
  - Encrypt with AES-256-GCM, a fresh nonce per value, and the key from `CREDENTIALS_KEY`.
  - Tokens never appear in JSON. A wrong key or tampered value fails closed.
  - Allow `platform = 'youtube'`.
- [ ] **M3.2 OAuth backend** (old M2.2). TikTok and Instagram reuse this connect pattern:
  1. `POST /platform-accounts/youtube/authorize` saves a random, single-use `state` for this user that expires in 10 minutes. It returns Google's consent URL with `access_type=offline`, `prompt=consent`, and the scopes `youtube.upload` and `youtube.readonly`.
  2. Google sends the browser to a **web page**, `/connect/youtube/callback`. That page posts `code` and `state` to `POST /api/platform-accounts/youtube/callback` with the Clerk token.
     - Why a web page: the API authenticates with a bearer header, which a browser redirect can't carry. Going through the page keeps one auth model.
  3. The API checks the state (same user, not expired, not used) and exchanges the code using the client secret.
  4. It calls `channels.list?mine=true` and upserts the account: `external_account_id` is the channel ID, `display_name` is the channel title.
     - Same channel, same user → update the tokens. Same channel, different user → 409.
- [ ] **M3.3 Connect UI** (old M2.3). A "Connect YouTube" button, the connected channel's name, and a clear message if the creator cancels on Google's screen. From here on, the "create fake account" button only shows when a dev setting is on, so real creators never see it.
- [ ] **M3.4 Provider boundary** (old M2.4). Extract only what the fake and YouTube publishers share. Don't design for TikTok or Instagram yet; M4 reshapes it into steps.
- [ ] **M3.5 YouTube uploader** (old M2.5). A resumable upload:
  - Start a session, then PUT the file.
  - After a 5xx or a dropped connection, query `Content-Range: bytes */{size}` and resume from the `Range` in the 308 response.
  - Refresh the access token when it expires. `invalid_grant` sets `needs_reconnect`.
  - `quotaExceeded` and `uploadLimitExceeded` fail the post with a readable reason.
- [ ] **M3.6 YouTube post settings.** Add `options JSONB` to `posts`, validated per platform in Go. YouTube needs a title (max 100 characters), a description, privacy (public, unlisted or private), and a made-for-kids answer (required, no default).
- [ ] **M3.7 Publish to YouTube** (old M2.6). The route picks the publisher by the account's platform. It saves the video ID and shows `https://www.youtube.com/watch?v={id}`.

**How we test it**
- **Automated** (in CI, never against real Google). Use `httptest` fakes for Google's token endpoint, `channels.list` and the upload endpoint, wired in through the M2.1 base-URL config.
  - **State:** wrong user, expired, reused or tampered → rejected, and the code exchange is never called.
  - **Tokens:** the raw database row doesn't contain the plaintext, and no JSON response contains a token.
  - **Upload:**
    - Plain success works.
    - A 503 halfway resumes from the reported byte; assert the fake received each byte exactly once.
    - A 401 triggers one refresh and one retry.
    - `invalid_grant` sets `needs_reconnect`, and a quota error gives `failed` with its reason.
  - **Ownership:** someone else's account → 404; a channel already owned by another user → 409.
- **Manual** (runbook):
  - Use a test Google account with a channel, listed as a test user. Connect it, publish the 5 s vertical MP4 as **unlisted**, open the link and check it plays.
  - Publish once more as public, to confirm uploads really aren't forced private.
  - Check quota use in the Cloud Console.
  - Time a 100 MB publish end to end and write it down; M4's decision depends on it.

**Done when:** a video published from Mesh plays on YouTube from the link Mesh shows. → **Gate 1 for YouTube.**

**Review before moving on:** How long did a real upload hold the request open? What broke when the network dropped? The answers decide how much of M4 is needed.

**Access track:** record the demo now and submit Google sensitive-scope verification. It needs the homepage and privacy policy on the verified domain, a justification for both scopes, and an unlisted demo video. Until it's approved, every creator must be added as a test user and will have to reconnect weekly.

---

## M4: Background publishing and multi-account publish

**Goal:** Publish returns instantly and each post moves forward in the background. A creator can post one video to several accounts at once, and a restart never loses or doubles a post.

**Why now:** TikTok and Instagram are asynchronous by design, so we poll them for minutes. M3's timings show how long one real upload ties up a request. Postgres is already running, so this needs no new infrastructure.

**What's missing:** in-progress states, a worker, retries, protection against double posting after a crash, live status in the UI, and choosing several accounts.

**What's needed**
- [ ] **M4.1 Post states.** `queued → uploading → processing → published | failed`, plus `attempts`, `next_attempt_at`, `claimed_until`, `provider_ref` and `last_error`. `provider_ref` holds the YouTube session URI, the TikTok `publish_id`, or the Instagram container ID.
- [ ] **M4.2 Worker.** A loop in the API binary, behind a flag so it can also run as its own compose service.
  - It claims one due post (`FOR UPDATE SKIP LOCKED`, setting `claimed_until`), runs that post's next step, and saves the result.
  - It shuts down cleanly on SIGTERM.
  - Decision: Postgres, not SQS, until volume or isolation proves otherwise.
- [ ] **M4.3 Steps with checkpoints.** Each publisher exposes `Start`, `Upload` and `Check`. `Start` creates the upload or container and **saves `provider_ref` before any bytes are sent**.
  - Rule: if `provider_ref` already exists, never call `Start` again.
  - Rule: if a final call's outcome is unknown, run `Check` instead of repeating the call.
  - These two rules are what prevent duplicate posts.
- [ ] **M4.4 Retries.** Timeouts, 5xx and 429 retry with exponential backoff and jitter, up to 5 attempts. Validation errors, quota errors and revoked access fail at once with a readable reason. Auth failures also set `needs_reconnect`.
- [ ] **M4.5 Async publish API.** `POST /content/{id}/publish` takes a list of `{platform_account_id, caption, options}`. It checks eligibility (M2.4), creates every post as `queued` in one transaction, and returns 202.
- [ ] **M4.6 Publish screen, version 2.**
  - Account checkboxes, and one caption with per-platform overrides.
  - A status per platform that polls `GET /content/{id}/posts` while anything is in flight.
  - A link once published, the reason when failed, and a "Reconnect" button when needed.
- [ ] **M4.7 A controllable fake platform.** Make the fake asynchronous and scriptable: processing for N checks, failing once, failing for good, or hanging. It tests the state machine without real platforms.
- [ ] **M4.8 Orphan sweep.** At startup, delete media files that have no database row (closes the M1.4 known gap).

**How we test it**
- **Database:**
  - Two workers racing never claim the same post (run the claims concurrently in the test).
  - An expired claim is picked up again.
  - States only ever move forward.
- **Crash and resume, against the fake platform:**
  - Kill the worker right after `Start`, then restart it. It resumes, and the fake saw exactly one create.
  - When the outcome of the last step is unknown, the worker calls `Check` and creates nothing new.
  - A one-off failure is retried into `published`. A permanent failure is `failed` after one attempt.
- **UI:** publish to two fake accounts and YouTube at once; all three show progress and then a result.
- **Manual:** restart the `api` container in the middle of a YouTube upload. The post still finishes, and the channel ends up with exactly one copy.

**Done when:** the restart test passes against real YouTube, and Publish returns immediately.

---

## M5: TikTok end-to-end

**Goal:** A creator connects TikTok and publishes a video to it from Mesh.

**What's missing:** TikTok OAuth (possible now that M2 provides an HTTPS redirect), the posting screen TikTok requires, chunked upload, status polling, and TikTok's app review and audit.

**What's needed**
- [ ] **M5.1 OAuth backend.** Reuse the M3 connect pattern.
  - Scopes: `user.info.basic` and `video.publish`, plus `video.upload` if we keep the drafts route.
  - Identity: `open_id` from the user info endpoint becomes `external_account_id`, and the display name becomes the label.
  - Refresh tokens **rotate**. Save the new one in the same transaction as the refresh, or the next refresh fails.
  - Allow `platform = 'tiktok'`.
- [ ] **M5.2 Connect UI.**
- [ ] **M5.3 The TikTok post screen.** TikTok's content sharing guidelines require each of these, and the audit checks them:
  - Call `creator_info/query` first, and show the creator's nickname.
  - A privacy dropdown built from `privacy_level_options`, **with nothing selected by default**.
  - Comment, Duet and Stitch toggles, off by default, and greyed out when the creator has turned them off.
  - A commercial content toggle (off by default) with "Your brand" and "Branded content". Block Publish when the toggle is on and neither is ticked. Branded content can't be private.
  - The line "By posting, you agree to TikTok's Music Usage Confirmation", using TikTok's wording variants for branded content.
  - A preview of the video (from the M2.5 link), with no watermark, and an editable title and hashtags.
  - Block videos longer than `max_video_post_duration_sec`, and stop if TikTok says the creator can't post right now.
  - Upload only after the creator clicks Post, and tell them processing can take a few minutes.
- [ ] **M5.4 TikTok publisher** (using the M4 steps):
  - **`Start`:** `POST /v2/post/publish/video/init/` with the screen's choices plus `source: FILE_UPLOAD`, `video_size`, `chunk_size` and `total_chunk_count`. Save the `publish_id` immediately.
  - **`Upload`:** PUT the chunks in order with `Content-Range`.
    - Chunks are 5–64 MB; the last one can be up to 128 MB.
    - A file under 5 MB goes as a single chunk.
    - `total_chunk_count = floor(size / chunk_size)`, and the remainder rides on the last chunk.
    - The upload URL lasts one hour.
  - **`Check`:** `POST /v2/post/publish/status/fetch/` until `PUBLISH_COMPLETE` or `FAILED`. Stay under 30 status calls and 6 inits per minute.
  - **Error mapping:**
    - `unaudited_client_can_only_post_to_private_accounts` → "Set your TikTok account to private until Mesh passes TikTok's review".
    - `spam_risk_too_many_posts`, `reached_active_user_cap` and `privacy_level_option_mismatch` → failed, with the reason.
    - 429 → retry later.
- [ ] **M5.5 Decide on the drafts route** (after a sandbox test).
  - `POST /v2/post/publish/inbox/video/init/` (scope `video.upload`) sends the video to the creator's TikTok inbox, where they finish posting in the app.
  - TikTok's docs apply the private-only rule to Direct Post, and don't say whether it covers this route.
  - If it doesn't, this is a way to get public TikTok posts before the audit clears.

**How we test it**
- **Automated, against a fake TikTok server:**
  - OAuth: state, code exchange, user info.
  - Token rotation: two refreshes in a row both succeed, which proves the rotated token was saved.
  - Chunk planner table: 1 MB, 5 MB, 64 MB, 64 MB + 1 byte, and 100 MiB. The last chunk is never over 128 MB.
  - `Start` is built only from explicit choices; a missing privacy choice is a 400 from our own API.
  - Polling runs until done. Every TikTok error code maps to the right state and message. The 6-per-minute init limit is respected.
- **UX checklist:** one test per required element (no default privacy, toggles disabled according to `creator_info`, disclosure rules, consent text, the duration block). Screen-record the result; it's the demo for the review.
- **Manual:** use a TikTok test account set to **private** and added as a sandbox target user. Connect it, publish, and wait for `PUBLISH_COMPLETE`. The video shows as "Only me" in the TikTok app.

**Done when:** a real video from Mesh appears on the test TikTok account (private until the audit). → **Gate 1 for TikTok.**

**Access track:**
- Submit TikTok app review with the sandbox demo. It needs a real website with visible ToS and privacy links, a justification per scope, and demo videos. TikTok says review takes several days to two weeks.
- After approval, the production client still posts private-only, for at most 5 creators per 24 h. Request the Content Posting API audit to lift that limit (Gate 2).

---

## M6: Instagram end-to-end

**Goal:** A creator connects an Instagram professional account and publishes a Reel from Mesh.

**What's missing:** Instagram OAuth, keeping long-lived tokens alive, the container → poll → publish flow, and Meta's required callbacks. The public video link already exists from M2.5.

**What's needed**
- [ ] **M6.1 OAuth backend.** Use Business Login for Instagram with the M3 connect pattern.
  - Scopes: `instagram_business_basic` and `instagram_business_content_publish`.
  - Exchange tokens on the server: the code (single use, valid 1 h) for a short-lived token (1 h), then that for a long-lived token (60 days).
  - Read the profile. If it isn't a professional (Business or Creator) account, stop and show how to switch.
  - Allow `platform = 'instagram'`.
- [ ] **M6.2 Token upkeep.** A daily worker sweep refreshes long-lived tokens that are at least 24 h old (`ig_refresh_token`). A token that went 60 days without a refresh can't be revived, so mark it `needs_reconnect`.
- [ ] **M6.3 Meta callbacks.** Deauthorize and data-deletion endpoints.
  - They're public (no Clerk) and check Meta's signed request against the app secret.
  - They delete our tokens and return the confirmation code and a status URL.
  - Add both to the gateway and the web rewrites.
- [ ] **M6.4 Connect UI.** It explains the professional-account requirement up front.
- [ ] **M6.5 Instagram publisher** (using the M4 steps):
  - **Pre-check:** `content_publishing_limit`, which allows 50 posts per 24 h.
  - **`Start`:** `POST /{ig-user-id}/media` with `media_type=REELS`, `video_url` set to a fresh M2.5 link (valid for at least 1 h), `caption` and `share_to_feed`. Save the container ID.
  - **`Check`:** `GET /{container-id}?fields=status_code`.
    - `IN_PROGRESS` → wait, roughly once a minute, backing off.
    - `FINISHED` → publish.
    - `ERROR` or `EXPIRED` → failed (containers expire after 24 h).
  - **Publish:** `POST /{ig-user-id}/media_publish?creation_id=…` returns a media ID. Then read its `permalink`.
  - **Duplicate guard:** if the publish outcome is unknown, check the container. `PUBLISHED` means it went through.
- [ ] **M6.6 Instagram post settings.** Caption (max 2,200 characters, 30 hashtags and 20 @-mentions), share to feed, and an optional cover frame.

**How we test it**
- **Automated, against a fake Instagram server:**
  - Token exchanges: code → short-lived token → long-lived token.
  - A personal account is rejected with instructions.
  - Refresh rules: no refresh before 24 h; refreshed before expiry; an expired token → reconnect.
  - Signed requests: valid, bad signature, wrong app secret.
  - Container states:
    - `IN_PROGRESS` several times → `FINISHED` → publish → permalink.
    - `ERROR`, and `EXPIRED`.
    - Unknown publish outcome with the container at `PUBLISHED` → no second `media_publish` call.
  - Limit reached → the post fails with a reason and no container is created.
- **Manual:**
  - Use an Instagram professional test account that's a tester. Connect it, publish the vertical MP4, and check the Reel appears and the permalink opens.
  - Publish the moov-at-end fixture; this proves the M2.3 remux works.
  - Try the 2 s clip. Mesh should block it before sending anything.

**Done when:** a Reel published from Mesh is live on the tester account. → **Gate 1 for Instagram.**

---

## ════ Gate 1: the product works ════

One video, uploaded once and published from one screen, goes to YouTube (public), Instagram (public, on a tester account) and TikTok (private until the audit). Everything happens on our own test accounts, with status and links shown in Mesh. Run the full runbook and record it; that recording is the demo for every platform review.

**Review before M7**
- Is 100 MiB enough for real creator files?
- Is the Postgres worker keeping up?
- How often did connections need reconnecting?
- Did creators understand per-platform eligibility and the TikTok screen?

---

## M7: Public beta (hosted, reviewed, open to any creator)

**Goal:** A creator who isn't on any of our test lists signs up at our domain, connects all three accounts and posts publicly.

**What's missing:**
- Hosting. Reviewers and creators can't reach a laptop, and Meta requires an app it can test from outside.
- Durable media storage and a production Clerk instance.
- The platform approvals.
- A way to disconnect an account.

**What's needed**
- [ ] **M7.1 Object storage.** An `ObjectStore` interface with local and S3 implementations. New uploads go to a private S3 bucket, and the M2.5 links become S3 presigned URLs without their callers changing.
- [ ] **M7.2 Upload straight to S3.** The browser uploads with a presigned PUT, then the API probes and registers the file. This removes the in-memory buffering in Next.js (the M1.4 known gap) and lets us raise the 100 MiB cap toward Instagram's 300 MB.
- [ ] **M7.3 Infrastructure** in Terraform, as the brief specifies, with one reviewable PR for each of:
  - domain and TLS (Route 53, ACM)
  - container images (ECR)
  - RDS Postgres with backups
  - ECS Fargate services for web, gateway and API/worker
  - an ALB in front of the web service only, matching today's compose where only web is public
  - Secrets Manager for Clerk, the provider secrets, and the encryption and link-signing keys
  - migrations as a one-off task before each release
  - rollback to the previous task definition
- [ ] **M7.4 Production config.** A Clerk production instance, `APP_ORIGINS` set to our domain, and our domain's redirect URIs registered in all three developer apps.
- [ ] **M7.5 Disconnect.** `DELETE /platform-accounts/{id}` revokes the token at the platform where possible and deletes our copy. The platforms expect creators to be able to revoke access and have their data deleted.
- [ ] **M7.6 Submit the reviews.**
  - **Google:** move the consent screen to In production, and complete sensitive-scope verification if it wasn't done in M3.
  - **TikTok:** the Content Posting API (Direct Post) audit.
  - **Meta:** App Review for Advanced Access to both Instagram permissions.
    - It needs a screencast per permission, reviewer instructions with a test login, the privacy policy and the data-deletion URL.
    - Business Verification must be finished first, with at least one successful API call per permission.

**How we test it**
- **Infrastructure:**
  - Each PR's `terraform plan` is reviewed.
  - Health checks pass through the ALB, and the migration task succeeds.
  - No secrets appear in images or in Terraform state.
  - Restore an RDS snapshot into a scratch database once, to prove backups work.
- **Product:** run the full Gate 1 runbook against the hosted domain.
- **Gate 2 acceptance:** someone else's accounts, on no test list anywhere, sign up, connect all three and publish. That should produce three public posts.

**Done when (the goal):** Gate 2 acceptance passes.

---

## Testing across all milestones

**Layers**
1. **Unit tests for pure logic:** eligibility, chunk planning, error mapping, media links and encryption.
2. **Provider client tests** against `httptest` fakes of each platform API. They use response fixtures saved in `testdata/` from real calls, with tokens stripped out. Every provider base URL comes from config so a fake can stand in.
3. **Database tests** against real Postgres, using the existing `DATABASE_URL` pattern in CI.
4. **Worker state-machine tests** driven by the controllable fake platform (M4.7), including crash and resume.
5. **A manual end-to-end runbook,** `docs/runbooks/publish-e2e.md`, run with real test accounts at the end of each platform milestone and before every review submission.
6. **The pipeline smoke test** (M1.12), which walks the whole fake publish path in CI after every change. A Playwright browser test can be added once Clerk test keys are stored as CI secrets.

**Rule:** CI never calls a real platform (quota, secrets, flakiness). Real-platform checks are manual and written down.

**Test accounts**

| Platform | Accounts | Notes |
|---|---|---|
| YouTube | 2 Google accounts with channels, added as test users | Publish as unlisted by default |
| TikTok | 2 accounts set to **private**, added as sandbox target users | Posts are "Only me" until the audit |
| Instagram | 2 professional (Creator) accounts, added as Instagram testers | Reels are public, so use throwaway accounts |
| Outsider | 1 account per platform that is on no test list | Gate 2 acceptance only |

**Test videos.** Generate them with ffmpeg rather than editing by hand. Commit the small ones to `testdata/`, and generate the 4K and ~100 MiB files inside the tests.

```sh
# Good file: 5 s, 1080x1920, H.264 + AAC, moov atom first
ffmpeg -f lavfi -i testsrc2=size=1080x1920:rate=30 -f lavfi -i sine=frequency=440 \
  -t 5 -c:v libx264 -pix_fmt yuv420p -c:a aac -movflags +faststart vertical-5s.mp4

# Same, but moov atom at the end (ffmpeg's default): proves the M2.3 remux
ffmpeg -f lavfi -i testsrc2=size=1080x1920:rate=30 -f lavfi -i sine=frequency=440 \
  -t 5 -c:v libx264 -pix_fmt yuv420p -c:a aac vertical-5s-moov-end.mp4

# Too short for Instagram (minimum 3 s)
ffmpeg -f lavfi -i testsrc2=size=1080x1920:rate=30 -f lavfi -i sine=frequency=440 \
  -t 2 -c:v libx264 -pix_fmt yuv420p -c:a aac -movflags +faststart vertical-2s.mp4

# WebM: rejected at upload once M2.3 lands
ffmpeg -f lavfi -i testsrc2=size=1080x1920:rate=30 -t 5 -c:v libvpx-vp9 vertical-5s.webm

# 4K vertical: too wide for Instagram (max 1920 px)
ffmpeg -f lavfi -i testsrc2=size=2160x3840:rate=30 -f lavfi -i sine=frequency=440 \
  -t 3 -c:v libx264 -pix_fmt yuv420p -c:a aac -movflags +faststart vertical-4k.mp4
```

---

## Risks and open questions

- **Meta Business Verification checks a real business.** It asks for legal business details and documents. If Mesh isn't a registered company yet, that blocks Instagram at Gate 2. Gate 1 doesn't need it.
- **The TikTok audit is strict.** Build the M5.3 screen exactly to the guidelines from day one. If the drafts route (M5.5) turns out not to be restricted, it's the fallback.
- **Platform rules move.** YouTube has dropped its private-only rule for unverified projects, and Meta's own pages disagree on Instagram's daily limit (50 vs 100). Re-check section 3 before each milestone, and treat the live `content_publishing_limit` value as the truth.
- **Limits at beta scale:**
  - YouTube: 100 uploads/day for the whole project. Use the audit form for more when needed.
  - Instagram: 50 posts per 24 h per account.
  - TikTok: about 15 posts/day per creator, and 5 creators per 24 h before the audit.
- **Connections expire.**
  - Google's Testing mode expires them weekly.
  - Instagram tokens die after 60 days without a refresh.
  - TikTok refresh tokens rotate on every use.
  - The "Reconnect" path in M4.6 isn't optional.
- **Phones record in 4K.** iPhones often record in 4K, which Instagram rejects (over 1920 px wide). Without transcoding, Mesh can only explain the problem. If this turns out to be common, transcoding is the first thing to add after the goal.
- **File size.** Uploads are capped at 100 MiB and pass through the Next.js proxy until M7.2.

---

## After the goal

Next come metrics (the old M3: views, likes and comments per post, starting with YouTube), scheduling, comparison across platforms, and more platforms, following the checklist's "Later, only when justified" list.

---

## Sources (checked 1 Dec 2026)

**YouTube and Google**
- [Videos: insert](https://developers.google.com/youtube/v3/docs/videos/insert)
- [Quota costs](https://developers.google.com/youtube/v3/determine_quota_cost)
- [Quota and compliance audits](https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits)
- [Resumable upload protocol](https://developers.google.com/youtube/v3/guides/using_resumable_upload_protocol)
- [OAuth 2.0 for web server apps](https://developers.google.com/identity/protocols/oauth2/web-server)
- [Sensitive scope verification](https://developers.google.com/identity/protocols/oauth2/production-readiness/sensitive-scope-verification)
- [Testing status, test users and 7-day expiry](https://support.google.com/cloud/answer/15549945)

**TikTok**
- [Content Posting API: get started](https://developers.tiktok.com/docs/en/content-posting-api-get-started)
- [Direct Post reference](https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post)
- [Media transfer guide](https://developers.tiktok.com/docs/en/content-posting-api-media-transfer-guide)
- [Content sharing guidelines](https://developers.tiktok.com/docs/en/content-sharing-guidelines)
- [Query creator info](https://developers.tiktok.com/docs/en/content-posting-api-reference-query-creator-info)
- [Get post status](https://developers.tiktok.com/docs/en/content-posting-api-reference-get-video-status)
- [Upload to inbox (drafts)](https://developers.tiktok.com/docs/en/content-posting-api-get-started-upload-content)
- [Login Kit for Web](https://developers.tiktok.com/docs/en/login-kit-web)
- [User access token management](https://developers.tiktok.com/docs/en/oauth-user-access-token-management)
- [Sandbox](https://developers.tiktok.com/docs/en/add-a-sandbox)
- [App review guidelines](https://developers.tiktok.com/docs/en/app-review-guidelines)

**Instagram and Meta**
- [Content publishing](https://developers.facebook.com/documentation/instagram-platform/content-publishing)
- [IG User Media (Reel specs)](https://developers.facebook.com/docs/instagram-platform/instagram-graph-api/reference/ig-user/media/)
- [Content publishing limit](https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/content_publishing_limit)
- [Business Login for Instagram](https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-instagram-login/business-login)
- [Instagram Platform overview (access levels)](https://developers.facebook.com/documentation/instagram-platform/overview)
- [App Review for Instagram](https://developers.facebook.com/docs/instagram-platform/app-review)
- [Create an Instagram app (testers, callbacks)](https://developers.facebook.com/documentation/instagram-platform/create-an-instagram-app)
- [Community report: Business Verification in review for 10+ days](https://communityforums.atmeta.com/questions-and-discussions-26/business-verification-in-review-10-days-blocking-app-review-submission-177498)
