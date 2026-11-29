# Changelog

All notable changes to AxiaOps are documented in this file.

The format is based on [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html)
under the conventions captured in [`docs/DEVELOPER_GUIDE.md`](docs/DEVELOPER_GUIDE.md) § 8.

## How to update

When opening a `release: X.Y.Z` PR from `develop` into `main`, move entries from
`## [Unreleased]` into a new section headed `## [X.Y.Z] — YYYY-MM-DD` and rotate
the compare links at the bottom of the file. Day-to-day PRs into `develop` add
entries under `## [Unreleased]` only — never edit a published version section
after its tag is cut.

Each version section uses these subheadings, in this order, omitting empty ones:

- **Added** — new features.
- **Changed** — changes in existing behaviour that don't break public contracts.
- **Deprecated** — soon-to-be-removed features, kept working for now.
- **Removed** — features deleted in this release.
- **Fixed** — bug fixes.
- **Security** — vulnerability fixes and hardening.

## [Unreleased]

### Fixed

- Queue: a process that fell back to the synchronous queue because Redis was
  unreachable at startup now keeps retrying in the background and switches to
  Redis as soon as it is reachable, instead of staying on sync for its whole
  lifetime. Previously an ingestion pod that lost the startup race against
  Valkey silently stopped processing scans (jobs the API pushed to Redis sat
  unconsumed) until restarted. A failed Redis connect attempt no longer leaks
  its client either (#51).

## [0.3.0-alpha.7] — 2026-11-29

### Fixed

- Login: password managers (e.g. Bitwarden) no longer wipe the autofilled
  password. Autofill re-announces the same email value, which used to reset
  the form, unmount the password field and re-run SSO discovery in a loop;
  repeats of an already-resolved email are now ignored (#110).

## [0.3.0-alpha.6] — 2026-11-28

### Added

- Self-service **change password** and **change email**
  (`POST /v1/auth/change-password`, `POST /v1/auth/change-email`) with a new
  "Email & Password" section on My Profile. Both require the current password,
  sign out the user's other sessions, and write audit events
  (`user_password_changed`, `user_email_changed`). New passwords are screened
  against the breach corpus and the user's own email/name. SSO-managed
  accounts are excluded. There is no email verification for the new address
  (#107, #108).
- Docker Compose deployment path under `deploy/docker/`, including a
  standalone external-database compose file (#99, #105).

### Changed

- Documentation: README tagline, website deployment guides and image tags
  corrected (#104, #106).

## [0.3.0-alpha.5] — 2026-09-11

### Fixed

- Trend screen's headline waste figure no longer averages `total_monthly_cost` across the selected window — averaging a point-in-time rate across days where it changed (e.g. mostly $0, then real waste appearing) produced a number that didn't correspond to any real moment and structurally under-reported currently-trending-up waste. It now shows the currently-displayed scan's own value directly: the latest scan by default, or the exact value of a clicked history point.
- Trend and Overview ("Monthly Waste" card) delta badges (`▲`/`▼ %`) no longer produce a nonsensical percentage (e.g. `▲ 144000.0%`) when the window's starting cost is near $0 — both now report a qualitative "new waste" / "waste cleared" badge instead of dividing by an artificial floor, falling back to a real percentage only when both ends of the window have a genuine non-zero baseline.
- Day-bucketing feeding both of the above (`aggregateToDays`, `latestPerAccountPerDay` on Trend; `computeDailyTotals` on Overview) no longer double-counts an account rescanned multiple times in one day — it now takes the latest reading per account per day instead of summing every scan. It also now buckets by the viewer's local calendar day instead of slicing the raw UTC timestamp, which previously could silently merge two real calendar days into one for viewers far enough ahead of UTC.

## [0.3.0-alpha.4] — 2026-09-07

### Added

- Access-key accounts (`createAccount`/`updateAccount`/`createDraftAccount`) now validate `access_key_id`, `secret_key`, and `region` against AWS's own published formats before accepting them, both server-side and in the Connect/Account Settings forms. Previously any string was accepted, AES-encrypted, and stored, with a bad value only surfacing opaquely on the account's first scan attempt.

### Changed

- `ci.yml` now skips the full test/build suite (unit, integration, e2e, production-build verification) for changes that only touch docs, the website, or Terraform — those jobs report as skipped rather than actually running, since none of them exercise anything those paths touch. Required status checks still get satisfied by a skipped conclusion, so this doesn't affect merge gating.

## [0.3.0-alpha.3] — 2026-09-07

### Fixed

- Dashboard: the cost drill-down panel's per-resource breakdown listed the general "no resource_id" row as its own "No resource ID" entry next to the real resource-level rows it already contains — a general row's amount is the whole day-level total for the service, so line items that also carry a resource_id are already summed into it. Showing both double-counted the same dollars, one level deeper than the panel-total fix in `0.3.0-alpha.2`. The breakdown now prefers resource-level rows when they exist and drops the general row entirely, falling back to it only when a service has no resource-level data at all.

## [0.3.0-alpha.2] — 2026-09-07

### Changed

- Helm chart: Bumped chart version to `0.3.7` and `appVersion` to `0.3.0-alpha.1`. The published `0.3.6` chart predated both the `axiaops-io` org move and this release, so its default `image.registry`/`appVersion` were stale.

### Fixed

- Dashboard: the cost drill-down side panel's TOTAL/PERIOD stats summed raw `cost_records` without deduping the two granularities the CUR migration introduced (a general per-day row plus resource-level rows breaking that same spend down further), so any service with resource-level attribution showed exactly 2x its real cost in the panel header. The panel now reuses the same dedup helper the by-service table already applied.

## [0.3.0-alpha.1] — 2026-09-06

Alpha for this specific release — the new CUR capability is still actively
being hardened (see Fixed below), not yet design-partner ready. The existing
Cost Explorer path is unaffected and remains at its prior beta maturity.

### Added

- **AWS Cost and Usage Report (CUR) via Athena** as an alternative billing
  source to Cost Explorer. New AWS account connections default to CUR;
  existing Cost Explorer accounts are unaffected. Onboarding automates the
  CUR export and Athena/Glue setup via a bundled CloudFormation template
  (including a Lambda custom resource), with an advanced manual-configuration
  option in the dashboard for hand-rolled setups.
- Tax is now surfaced as its own cost line item, instead of being folded into
  the underlying service.
- Foreign key constraints on `internal_account_id`/`account_id` across
  `cost_records`, `resource_records`, `zombie_records`, `zombie_snapshots`,
  and `dismissed_zombies`, preventing orphaned records if an account is
  deleted.

### Fixed

- **Two accounts connected to the same underlying AWS account (e.g. a Cost
  Explorer account and a CUR account pointed at the same account for
  migration comparison) no longer clobber each other's cost data.** The
  `cost_records` upsert key didn't include `internal_account_id`, so
  whichever account scanned last silently reassigned the other's rows to
  itself — the other account would appear to have zero cost data despite
  having scanned successfully.
- New CUR-Athena account connections no longer ship pre-marked "connected"
  with a hardcoded placeholder S3 results bucket that never exists — every
  scan against it failed until manually patched. Accounts now correctly
  start in a pending-CUR-delivery state until the export is confirmed live.
- AxiaOps' own CUR pipeline infrastructure (the CUR setup Lambda's log
  groups) is excluded from zombie detection results, instead of flagging
  itself as a wasteful resource.
- Various CUR correctness fixes: Athena partition projection enabled (least-
  privilege S3 grants), every billing period a scan window spans is now
  enumerated, Credit/Refund CUR line items are netted instead of dropped,
  negative-cost records no longer miscounted, CUR config fields validated
  against Athena/Presto injection.
- Redis queue connection now retries before falling back to the synchronous
  path, instead of only checking once at process startup.

## [0.2.0-beta.9] — 2026-09-02

### Added

- **Microsoft Teams notification channel.** Admins can now configure a Microsoft Teams webhook via **Settings → Integrations** to receive post-scan digests. Messages use the Adaptive Card format (compatible with Teams Workflows). Config masking, delivery logs, and trigger rules match the existing Slack/Email channels.

## [0.2.0-beta.7] — 2026-08-29

### Changed
- **Helm Chart**: Bumped chart version to `0.3.3` and appVersion to `0.2.0-beta.7`. Converted routing to standard Kubernetes `networking.k8s.io/v1` `Ingress` template.

## [0.2.0-beta.6] — 2026-08-29

### Added

- Helm chart: Added native `traefikIngressRoute` template support in `templates/ingressroute.yaml`.
- Helm chart: `api`/`ingestion` Services now carry `prometheus.io/scrape`,
  `prometheus.io/port`, and `prometheus.io/path` annotations, so a
  Kubernetes Prometheus's `kubernetes-service-endpoints` job discovers
  `/metrics` automatically — no per-target scrape config needed.
- CI: Added `make test-integration-sso` to `test-integration-api` workflow job.
- CI: Upstreamed `e2e-regression` workflow to run on PRs prior to image publishing.
- Documentation: Added "Deploying with Helm" section and GitHub Pages documentation links in `README.md`.
- Documentation: Complete overhaul and restructure of `docs/TESTING.md` and website testing guide into 5 clear execution layers.

### Changed

- Helm chart: `image.tag` now defaults to `Chart.yaml`'s `appVersion`
  instead of being required — `release.yml`'s promote step guarantees a
  real GHCR image exists for every `appVersion` the chart ships with, so
  the fallback always resolves to something actually published. Still
  overridable for testing an unreleased/manually-built tag.
- Helm chart: Bumped chart version to `0.3.1` and `appVersion` to `0.2.0-beta.6`.
- CI: Upgraded GitHub Action dependencies (`setup-node@v5`, `setup-go@v7`, `login-action@v4`, `golangci-lint-action@v9`).
- Website: Fixed hero logo scaling with `height: auto` and responsive `object-fit: contain`.

### Fixed

- SSO / OIDC: Corrected OIDC integration test fixture to invoke `CreateNativeInvitation` instead of `CreatePendingInvitation`.

## [0.1.0-alpha.32] — 2026-08-26

### Fixed

- `POST /v1/accounts/{id}/scan` tied its mark-scanning + enqueue write to
  the inbound request's context — a client disconnect mid-commit could
  leave the account stuck at `status='scanning'` with no scan job ever
  queued, invisible until the 15-minute stuck-scan recovery sweep. That
  write now runs on its own short, detached deadline instead.

## [0.1.0-alpha.31] — 2026-08-26

### Fixed

- dashboard: bootstrap form's `noValidate` was silently disabling the email
  field's own format validation, and the backend's `invalid_email`/
  `invalid_name`/`invalid_organization_name` error codes weren't mapped to
  specific messages — a malformed email submitted with no warning and
  came back as a generic "Setup failed" instead of a helpful message

## [0.1.0-alpha.30] — 2026-08-26

### Fixed

- Helm chart: `api`/`ingestion`/migrate Job now set `APP_VERSION` explicitly
  from `image.tag` rather than relying on the image's baked-in default —
  `release.yml` promotes an already-built commit image to the release tag
  instead of rebuilding, so the image-level `APP_VERSION` (set at
  `ci.yml` build time) can lag behind the tag actually deployed. Logs,
  `/version`, and `migration_history.applied_by_image` now correctly show
  the release tag.

## [0.1.0-alpha.29] — 2026-08-26

### Added

- example `ExternalSecret` manifests for wiring the chart's two required
  Secrets from AWS Secrets Manager via External Secrets Operator
  (`deploy/helm/axiaops/examples/external-secret-aws.yaml`)

### Fixed

- Helm chart: `api`/`ingestion` Deployments never wired `RUNTIME_ADMIN_DATABASE_URL` —
  only the migrate Job did — so both crash-looped outside DEV_MODE with
  "RUNTIME_ADMIN_DATABASE_URL is required"
- Helm chart README's Secret-creation example was missing `ingestion-shared-secret`,
  which `ingestion` requires outside DEV_MODE for HMAC auth with `api`

### Changed

- `release.yml` no longer rebuilds images from source — it promotes the
  already-built, already-e2e-tested `main-<shortsha>` commit image to the
  release tag instead (`docker buildx imagetools create`), so the release
  artifact is guaranteed byte-for-byte identical to what CI actually tested

## [0.1.0-alpha.28] — 2026-08-26

First release published from the public GitHub repository.

### Added

- publish the Helm chart as a standard chart repository (`helm repo add axiaops
  https://axiaops-io.github.io/axiaops/charts`), packaged and indexed alongside
  the docs site on GitHub Pages
- tag-triggered release builds (`release.yml`) — cutting a release tag now builds
  and publishes semver-tagged images and cuts a GitHub Release with generated notes

### Changed

- migrate CI from GitLab CI to GitHub Actions; images now publish to GHCR
- CI no longer builds or publishes a DEV_MODE-capable image variant — only the
  production shape is published; a DEV_MODE image is local-build-only

### Fixed

- Helm chart's `image.tag` no longer silently falls back to a non-existent tag —
  an unset value now fails the template render instead of deploying a broken
  image reference

## [0.1.0-alpha.27] — 2026-08-19

### Fixed

- stop cost-record retention tests from rotting on a hardcoded fixture date

## [0.1.0-alpha.26] — 2026-06-12

### Added

- add license-independent build-version footer
- add Permissions-Policy header (N-5) to SPA nginx configs
- add resource-type sub-filter to cost screen
- expand breach corpus to ~10k via xato-net merge (2.7.11)
- screen passwords against an offline breach corpus (2.7.11)
- show invite link expiry in the result box
- surface invite-email outcome + frame link as fallback

### Changed

- ci(deploy): wire prod SMTP relay password into ECS deploy from CI var
- docs(dashboard): performance & state review — 2 high, 9 medium, 17 low findings
- ci(e2e): auto-trigger regression suite on all code-touching MRs
- docs(dashboard): note ordering constraint on resource-id prefix map
- docs: remove obsolete docs — point-in-time logs, brainstorms, superseded plans
- ci: reuse build:images in e2e instead of rebuilding from source
- ci: gate e2e:regression on unit+lint to skip it on fast failures
- ci: drop e2e:regression from build:images needs (it only added latency)
- ci: make both self-hosted CI jobs manual and independent
- chore: restore stray repo-root cmd binary to develop's version
- docs(tasks): sync 2.7.11 breach-corpus size with shipped ~10k corpus
- docs(auth): design password breach-corpus screening with offline HIBP
- ci(e2e): bake Playwright runner into hermetic image
- ci: rename self-hosted runner tag to `app`
- test(e2e): single auth-on lane — bootstrap ceremony + real cookie auth
- ci(e2e): add e2e stage + e2e:regression job; broaden plan to full suite
- test(e2e): add docker-compose e2e stack + make test-e2e
- test(dashboard): add Playwright e2e regression suite
- docs(e2e-plan): address !321 review — wording + "all pipelines?"
- docs: plan for a Playwright link-check E2E pipeline stage
- docs(rbac): design multi-owner support to remove single-owner SPOF
- docs(api): document SMTP invite-relay + PUBLIC_HOST knobs in .env.example
- chore(ci): set PUBLIC_HOST on dev-1/dev-2 deploys for invite emails
- chore(deploy): wire global SMTP relay into dev-1/dev-2 for invite emails
- docs(changelog): trim alpha.25 section to its one real entry

### Fixed

- enable Row-Level Security on users table (H-1)
- close dismiss modal before opening restore-confirm to prevent overlay focus fighting
- performance & state-management fixes across tenant + admin UIs
- mitigate invite-email header injection (N-2)
- gate e2e:regression on code_paths changes to unblock docs-only MRs
- send organization_id in the ingestion scan integration test
- clarify breach-corpus licensing and password-check policy sites
- eliminate network dependency from build and runtime
- bake runner deps into cached image (no runtime DNS)
- drop dns override — use runner's working default resolver
- point playwright container at public DNS for apt/npm
- gate postgres health on TCP to fix migrate startup race
- defer apt/npm to container start — build sandbox has no DNS
- make external-link liveness advisory, not fatal
- ESM-safe paths for setup session + storageState
- dashboard healthcheck IPv4 + dump logs on failure
- stop leaking integration test stacks on cancelled jobs
- scope Vitest to src/ so it ignores Playwright e2e specs
- backfill resource_records so every seeded zombie has a resource row
- use real anchors for in-app navigation (#130)


## [0.1.0-alpha.25] — 2026-06-06

### Added

- **Light/dark theme toggle on the native login screen.** The multi-tenant sign-in screen now carries a sun/moon toggle, matching the admin console. The shared pre-auth card styles gained a light palette alongside the existing dark one; the login screen follows the app theme — swapping the logo asset and persisting the choice via the existing `theme` localStorage key. The other four pre-auth screens are unchanged.


## [0.1.0-alpha.24] — 2026-06-06

### Changed

- **Graviton/ARM64 decision corrected back to "Declined — ECS Express is x86-only."** A prior rewrite of [`docs/graviton-arm-decision.md`](docs/graviton-arm-decision.md) had flipped the verdict to "Viable — Express supports ARM" on the strength of a third-party blog. Verified against the live AWS API on the prod account (2026-06-06) and disproven: `create/update-express-gateway-service` expose no `runtimePlatform`/`cpuArchitecture` field, and an Express service pointed at an arm64-only image fails to launch (`CannotPullContainerError … does not contain descriptor matching platform 'linux/amd64'`) — Fargate under Express hard-requires amd64 and doesn't infer arch from the manifest. The doc now carries the empirical evidence, documents the unofficial task-def-override hack (and why it self-reverts under Express's reconcile model, so it's unsafe for prod), and adds a recheck trigger for if/when AWS ships official Express ARM support.

### Added

- **Notification channels — email + Slack scan digests.** Admins can configure org-level outbound channels under **Settings → Integrations** (`/v1/channels`) that receive a savings digest after each scan. Email is SMTP/SES (no third-party SDK); Slack is an incoming webhook. Each channel has a trigger rule (`min_monthly_savings_usd` gate + `digest_top_n` body trim) and a **Test** button. Transport config (SMTP password / webhook URL) is AES-256-GCM encrypted at rest, masked as `***` on read, and scrubbed from delivery-error records. Dispatch is wired into the ingestion scan loop (best-effort, non-fatal) and every attempt is logged to a deliveries drawer. New permissions `channels:read` (viewer+) / `channels:manage` (admin+); migration `031_notification_channels`. Teams/Jira are pre-provisioned in the schema for follow-ups (#113/#114) but not yet shippable.

## [0.1.0-alpha.23] — 2026-05-30

### Fixed

- **Migrate task now auto-recovers from `migration_state.dirty=true`.** Previously, when a migration crashed mid-step (the alpha.20 prod incident was `ALTER ROLE NOSUPERUSER` rejected on RDS, leaving 029 half-applied with `dirty=true`), the wrapper silently skipped re-applying it on every subsequent boot. `runUpLoop` read `m.Version() → (29, true)`, then `idx.nextPendingUp(29, true)` found no `v > 29` and exited — golang-migrate's own `m.Steps(1)` would have raised `ErrDirty`, but we never reached the call. Net effect across alpha.21 and alpha.22: prod's `axiaops_runtime` role spent two release cycles missing `USAGE` on the schema, every table grant, and all 14 RLS bypass policies, surfacing only when alpha.22 actually wired `RUNTIME_ADMIN_DATABASE_URL` into the runtime path. This release adds a new `reapplyDirty` pass at the top of `runUpLoop` that rewinds via `m.Force(v-1)` and re-advances via `m.Steps(1)`, so the dirty version is re-applied under golang-migrate's normal success/failure machinery. The reapply is recorded as a distinct `migration_history` row with a `(dirty-recovery)` suffix in `name` so operators can tell recovery attempts apart from first-applies at a glance. After this release deploys to prod, the migrate task will idempotently re-run 029 and the role state heals automatically — no manual SQL. (`!273`)
- **Migration `021_native_auth` is now fully idempotent.** Retrofitted `CREATE TABLE sessions / password_resets / bootstrap_state` and `CREATE INDEX sessions_user_idx / sessions_expires_idx / password_resets_user_idx / password_resets_expires_idx` to use `IF NOT EXISTS`. Required by the new `reapplyDirty` recovery path — re-running a bare `CREATE TABLE foo` against an already-created `foo` would error "relation already exists" and infinite-loop the recovery. **Operator note:** because the file's SHA-256 changed, existing deployments (every env that applied 021 at the original SHA) will log `migration_history: file checksum drift detected` on every migrate run. The drift detector is non-strict by default (`MIGRATION_HISTORY_STRICT` is not set in any deploy/*.yml or .gitlab-ci.yml) so this is WARN noise, not a boot failure. Self-hosted operators who set `MIGRATION_HISTORY_STRICT=true` should either disable strict for the alpha.23 deploy or update the recorded SHA: `UPDATE axiaops.migration_history SET file_sha256='<new sha>' WHERE version=21 AND status='succeeded'`. (`!273`)

## [0.1.0-alpha.22] — 2026-05-30

### Fixed

- **`RUNTIME_ADMIN_DATABASE_URL` is now wired into the production ECS task
  definitions for `axiaops-api` and `axiaops-ingestion`.** The non-prod docker-
  compose deploys (`dev-1`, `dev-2`, `preview`, `staging`, `integration`) had
  been wired in `alpha.18`, but the `deploy:production` job in `.gitlab-ci.yml`
  generates ECS task-defs from a hand-written `secrets:` block (only the
  `migrate` task-def is Terraform-managed in aws-infra) — and that block was
  never updated. As a result, the `alpha.20` and `alpha.21` prod deploys
  produced task-defs missing the new env var, and both binaries
  (`api/cmd/main.go:73`, `ingestion/cmd/main.go:718`) `die()` at startup
  outside `DEV_MODE` with `storage: RUNTIME_ADMIN_DATABASE_URL is required`.
  ECS Express's deployment circuit-breaker rolled the api service back to
  `alpha.19` (reads kept working), but the ingestion service stayed on the
  new task-def in an open crashloop — no scheduled scans ran for ~2 hours
  on `2026-05-30`. This release adds the missing entry to both task-def
  `secrets:` blocks, loads `secret_arn_{api,ingestion}_runtime_admin_database_url`
  from the `/axiaops/prod/platform/*` SSM inventory (already published by
  aws-infra `!51`), and adds the standard `:?` "aws-infra not applied yet?"
  guards so a future un-applied state fails the deploy fast instead of
  silently shipping a crashloop again. (`!268`)

## [0.1.0-alpha.21] — 2026-05-30

### Fixed

- **Migration `029_runtime_admin_role` now applies on AWS RDS.** The original
  statement `ALTER ROLE axiaops_runtime NOSUPERUSER NOCREATEDB NOCREATEROLE
  NOINHERIT;` is rejected on RDS with `permission denied to alter role, Only
  roles with the SUPERUSER attribute may change the SUPERUSER attribute`.
  PostgreSQL requires the *caller* to be a true superuser before it can touch
  the SUPERUSER attribute on any role — even setting it to `NOSUPERUSER`-which-
  it-already-is. RDS's `axiaops_owner` is in `rds_superuser`, which is not a
  true superuser (same restriction that previously blocked `BYPASSRLS`). The
  three re-asserted defaults (`NOSUPERUSER` / `NOCREATEDB` / `NOCREATEROLE`)
  are already what `CREATE ROLE` set; only `NOINHERIT` is a real change.
  Migration now reads `ALTER ROLE axiaops_runtime NOINHERIT;`. End state
  identical on non-prod envs where 029 already applied (file SHA changes; the
  hash-drift detector will warn at the next migrate run — non-strict, no
  divergence in DB state). First successful application on prod.

## [0.1.0-alpha.20] — 2026-05-30

### Added

- **`RUNTIME_ADMIN_DATABASE_URL`** — least-privilege RLS-bypass connection
  (`axiaops_runtime`: DML + per-table bypass policies, **no DDL / no ownership**)
  used by api + ingestion for pre-auth / cross-org reads (native login,
  `/v1/me`, scheduled-scan enumeration, GDPR purge, stuck-scan recovery).
  Required outside `DEV_MODE`; the migrate task continues to use
  `MIGRATION_DATABASE_URL` (`axiaops_owner`). Migration `029_runtime_admin_role`
  introduces the role and policies. See `docs/runtime-admin-db-role.md`.

### Changed

- **Postgres image pinned to `postgres:17.5-alpine`** across local
  docker-compose, integration test stacks, the CI `test:storage` service
  container, `make` test targets, and the `aws-prod-sql` skill's throwaway VPC
  container. Matches the deployed envs (every self-hosted DB runs PG 17)
  and prod RDS (`engine_version = 17.5`). Local + CI were previously
  drifting on `postgres:16-alpine`.
- **Valkey image pinned to `valkey/valkey:8.1-alpine`** across `docker-compose.yml`
  and `deploy/*.yml`. Was floating on the `8-alpine` major tag.
- **Bootstrap install-token help in the dashboard is now deployment-aware** —
  points operators at the right retrieval surface per deployment shape
  (CloudWatch on ECS, `docker compose logs` for self-hosted, etc.) instead of
  one-size-fits-all copy.
- **CI:** API pipelines label themselves via `workflow:name` for cleaner
  pipeline listings.

### Removed

- Residual Kinde + Expo / React-Native references purged from docs and code.
  The product has shipped on native auth and a Vite + React web dashboard for
  some time; these were stale leftovers.

### Security

- **Runtime services no longer hold schema-owner privileges in non-dev envs.**
  Previously api + ingestion containers connected as `axiaops_owner` (the
  DDL/ownership-holding migrate role) to bypass RLS on cross-org reads — an
  RCE in either always-on container got the keys to reshape the schema.
  Migration `029` introduces the `axiaops_runtime` role with per-table
  permissive RLS-bypass policies (DML-only, no DDL, no ownership) and the
  runtime services now read `RUNTIME_ADMIN_DATABASE_URL`. The
  `MIGRATION_DATABASE_URL` connection is reserved for the one-off migrate
  task. Rolled out to preview / staging / demo / integration via this MR;
  the prod ECS task-def flip lands in the sibling `axiaops/aws-infra` repo.

## [0.1.0-alpha.19] — 2026-05-27

### Changed

- **Cache engine migrated from Redis to Valkey across all envs.** Container
  image: `redis:7-alpine` → `valkey/valkey:8-alpine`. Container name:
  `axiaops-redis-${DEPLOY_ENV}` → `axiaops-valkey-${DEPLOY_ENV}`. CLI
  invocations: `redis-server` / `redis-cli` → `valkey-server` /
  `valkey-cli`. Wire-protocol surfaces (`REDIS_URL`, `REDIS_PASSWORD`, the
  `/readyz` `"redis"` JSON key, the `redis://` URL scheme, the
  `github.com/redis/go-redis/v9` SDK, the `services/shared/{cache,queue}/redis/`
  Go package paths, and Prometheus metric names) intentionally stay —
  Valkey speaks RESP unchanged. Rationale: Redis 7.4+ relicense (RSALv2 /
  SSPL) makes the dependency awkward for self-hosted customers; Valkey 8
  is BSD-3 under Linux Foundation governance, drop-in compatible, and is
  what Debian / Ubuntu / Fedora / AWS ElastiCache now default to. The CI
  cleanup template lists both `axiaops-redis-${DEPLOY_ENV}` and
  `axiaops-valkey-${DEPLOY_ENV}` for a two-release rollback window
  (`docs/redis-to-valkey-migration.md` §3). Drop the redis-named entry
  after two release cycles.

## [0.1.0-alpha.18] — 2026-05-27

### Fixed

- **Account Settings screen now shows the right fields for role-mode accounts.**
  The screen rendered AWS Access Key ID + Secret inputs unconditionally; for
  customers onboarded via Launch Stack (role-based auth) those inputs were
  meaningless and the Save button rejected every submission with "Access Key
  ID is required". Role-mode accounts now show the Role ARN + ExternalId as
  read-only fields with a hint pointing to Connect → Role-based for
  re-verify-required changes; access-key accounts are unchanged.
- **Production dashboard footer no longer reports `dev · local`.** The
  `deploy:production` job's `npm run build` step never exported
  `VITE_APP_VERSION` / `VITE_APP_COMMIT_SHA`, so the bundle baked in the
  config.js fallback values. Every prod build since the S3+CloudFront
  migration shipped with `dashboard dev · local` in the footer. Now the
  exports mirror the existing Docker build args (tag → branch slug → SHA),
  giving operators a real identifier from a customer screenshot.

## [0.1.0-alpha.17] — 2026-05-27

### Fixed

- **Cross-account role onboarding (Verify step) no longer blocked on
  `sts:TagSession`.** The ingestion's cross-account `sts:AssumeRole` call
  no longer passes the `AxiaOpsOrg` session tag, which had required
  `sts:TagSession` on **both** the customer trust policy and the
  AxiaOps-side `AxiaOpsScanner` identity policy. Despite both grants being
  in place (verified via `aws iam get-role-policy` + `simulate-principal-
  policy`), an IAM regional propagation edge case in `eu-central-1` kept
  denying the call. The session tag was originally added "from day one"
  as future-proofing for SCP-based controls keyed on
  `aws:PrincipalTag/AxiaOpsOrg`, but no current feature consumes it, so
  removing it eliminates the entire two-sided permission requirement from
  the onboarding path. Re-introduce when an actual SCP key on
  `AxiaOpsOrg` ships.

### Changed

- **`test:integration:*` CI jobs only dump container logs + teardown on
  test failure.** Previously the `after_script` ran on every job exit,
  producing empty `--- logs <svc> ---` headers and a `cd: ... No such
  file or directory` line on every green pipeline (the Makefile target
  already tore down the stack on success). The block is now gated on
  `$CI_JOB_STATUS = failed` plus a directory-exists guard — silent on
  green, captures real container logs on red.

## [0.1.0-alpha.16] — 2026-05-27

### Added

- **One-click "Launch Stack" AWS onboarding.** Connect-account screen now
  offers a CloudFormation Launch Stack button that pre-fills the trust
  account ID and external ID and drops the operator into the AWS console
  with the template URL ready to apply. Reduces the cross-account role
  onboarding from "follow this 10-step runbook" to a single click for
  customers landing on Connect for the first time. Operator runbook at
  `docs/aws-account-onboarding.md`.
- **Read-only permissions policy surfaced in the Connect screen.** The
  account-onboarding panel now renders the exact AWS-managed read-only
  policy set the role will be granted, so customers can see and audit it
  before clicking Launch Stack instead of inferring it from documentation.
- **`gitlab-await-deploy-gate` skill.** New operator skill that watches a
  GitLab pipeline until its deploy gate is armed (manual stage available
  to click), without ever clicking it. Pairs with `gitlab-release` —
  release the tag, then run this skill to be paged the moment
  `deploy:production` is clickable.

### Fixed

- **BuildKit default attestations disabled on `build:images`.** BuildKit's
  default provenance + SBOM attestations were producing ECR images with
  manifest lists ECS Express Mode treats as multi-platform unknowns,
  causing pull-fail loops on deploy. Disabled at the buildx command level;
  also switched the env flag value to the literal `"true"` for readability.

## [0.1.0-alpha.15] — 2026-05-26

### Fixed

- **Role-based AWS account onboarding now works in production.** The prod
  dashboard is served as a static S3/CloudFront bundle (no nginx), so the
  runtime `window.__ENV__` injection used by the dev/staging Docker path never
  runs — the dashboard resolves `VITE_*` at build time only. The production
  build set no `VITE_AXIAOPS_AWS_ACCOUNT_ID`, so the Connect-account screen
  rendered "Role-based onboarding is not available in this environment" and fell
  back to access keys. The prod dashboard build now bakes it in (sourced from
  the deploy account — the principal customer trust policies allow on
  `sts:AssumeRole`), so the cross-account role-trust flow renders.

## [0.1.0-alpha.14] — 2026-05-26

### Fixed

- **Native login on self-hosted / production rejected every valid credential.**
  The api and ingestion containers were deployed without `MIGRATION_DATABASE_URL`,
  so `storage/postgres.NewWithOwner` silently fell back to the RLS-bound app
  pool. The native-login membership lookup (`LookupUserByEmail`) is
  pre-org-context and reads the RLS-protected `memberships` table with no
  `app.organization_id` set, so it returned zero rows and every login responded
  `401 invalid_credentials` regardless of password (bootstrap was unaffected — it
  sets the org GUC for its own membership insert). Wired the owner DSN into both
  services (aws-infra publishes `/axiaops/<env>/{api,ingestion}/MIGRATION_DATABASE_URL`)
  and added a startup fail-fast guard so a non-dev build refuses to start when
  it is missing — surfacing the misconfiguration as a red deploy instead of a
  green deploy serving broken auth.
- **Production deploy poll reads the correct ECS Express status path.** The
  steady-state poll queried the wrong key and logged `status=None`; corrected so
  the deploy reports the real service status.

## [0.1.0-alpha.13] — 2026-05-26

### Fixed

- **Production api → ingestion hop no longer 502s on a guessed hostname.** The
  deploy hardcoded `INGESTION_URL` to a deterministic
  `axiaops-ingestion.ecs.<region>.on.aws` name that never resolves — ECS
  Express assigns a random per-service suffix. The deploy now fetches the real
  endpoint from SSM (`/axiaops/prod/platform/ingestion_url`, published by
  aws-infra) with a sanity gate that fails early on a missing value, fixing the
  api container's credentials-verify and scan requests.
- **Production runtime secrets are now provisioned via SSM at deploy time.**
  `ENCRYPTION_KEY` and `AXIAOPS_LICENSE` are generated/minted and stored in SSM
  Parameter Store instead of Terraform state. The key is generated
  once-if-placeholder (hard-aborting on SSM read error to avoid orphaning
  encrypted account secrets) and synced across the api + ingestion slots (api
  is source-of-truth); the minted license (90-day token for production) is
  written to both SecureString params.
- **`ENCRYPTION_KEY` placeholder detection matches by prefix, not literal.** The
  deploy guard now detects the `PLACEHOLDER_*` prefix instead of an exact
  sentinel string, so a suffix rename on the aws-infra Terraform side can't
  silently break placeholder detection. A real 64-char lowercase-hex key can
  never match the prefix.

## [0.1.0-alpha.12] — 2026-05-26

### Fixed

- **Production api & ingestion containers now actually start.** The deploy's
  `update-express-gateway-service` payload omitted `command`; because the
  Express update *merges* the primary_container, the Terraform bootstrap's
  `sleep infinity` survived every deploy — the real image ran but the process
  never started (nothing on :8080/:8081, no logs, no first-run bootstrap
  banner, and the dashboard unreachable through CloudFront). The payload now
  sets `command` explicitly (`["./api"]` / `["./ingestion"]`), overriding the
  bootstrap sleep so the real binary runs.


## [0.1.0-alpha.11] — 2026-05-25

### Fixed

- **`deploy:production` dashboard publish no longer 403s on `index.html`.**
  The cache-control rewrite used a same-key `aws s3 cp` (s3→s3), whose
  HeadObject needs `s3:GetObject` — the write-only CI deploy role lacks it,
  so it failed `403 ... HeadObject ... Forbidden`. `index.html` is now
  excluded from the `aws s3 sync` and re-uploaded from the local build
  artifact with the no-cache header (a plain PutObject), preserving the
  role's least-privilege write-only posture.


## [0.1.0-alpha.10] — 2026-05-25

### Fixed

- **`deploy:production` completes the post-update steady-state wait on the
  pinned aws-cli.** The wait used `monitor-express-gateway-service
  --monitor-mode TEXT-ONLY`, but the pinned CI aws-cli (alpine 2.32.7)
  rejects that flag and the verb requires a TTY it has no way to provide in
  CI (the TTY-less `--mode TEXT-ONLY` only exists in aws-cli >= 2.34). The
  job now polls `describe-express-gateway-service` for `status=ACTIVE`
  instead — version-stable and TTY-free, with rollout verification via the
  `deploy-status` skill.


## [0.1.0-alpha.9] — 2026-05-25

Patch release on the `0.1.0-alpha` line — makes the first AWS production
deploy actually completable end-to-end. No schema or public-API changes.

### Fixed

- **`deploy:production` now completes on ECS Express.** The Express
  `update-express-gateway-service` call no longer sends `linuxParameters`
  or `healthCheck` in its primary-container payload — the verb rejects
  both, which aborted every tagged production deploy at the service-update
  step (after migrations had already applied). Container liveness stays
  gated at the ALB target group (Terraform-owned), so nothing is lost.
- **First-owner bootstrap is retrievable in production.** On ephemeral
  Fargate the install-token file is unreachable (no SSH / ECS Exec), so
  the api container now prints the single-use token to stdout
  (`BOOTSTRAP_PRINT_BANNER=true`) and disables the on-disk file
  (`BOOTSTRAP_TOKEN_FILE_PATH=""`). The token lands in CloudWatch
  (`/aws/ecs/axiaops-api`), making `POST /v1/auth/bootstrap` completable
  on a fresh production install. Capture it on first boot — a restart
  won't reprint.

## [0.1.0-alpha.7] — 2026-05-25

Patch release on the `0.1.0-alpha` line — fixes the `deploy:production` image so
the first AWS production deploy can complete. No schema or API changes.

### Changed

- `deploy:production` now runs on a **pinned current Alpine** (`image:
  alpine:3.23`) and installs its toolchain inline (`apk add --no-cache aws-cli
  docker-cli jq nodejs npm`), replacing the `0.1.0-alpha.6` custom prebuilt
  `amazonlinux:2023` image. The custom image was removed (Dockerfile +
  `build:ci-deploy-image` job + `CI_DEPLOY_IMAGE_TAG`): it was machinery a
  single, rarely-run, manual deploy didn't need. A current Alpine's apk repo
  carries aws-cli 2.32.7 (musl-native, with the ECS Express verbs), so the
  original "frozen `docker:24` shipped aws-cli 2.15.57" problem is solved by the
  base choice alone. A prebuilt image remains the documented upgrade path
  (issue #102) for if a second consumer or strict reproducibility appears.

### Fixed

- `deploy:production` failed on `0.1.0-alpha.6` at `xargs: command not found` —
  the `amazonlinux:2023` image was minimal and lacked `findutils`, which the
  SSM-chunking step needs. Alpine's busybox provides `xargs`/`find`, so the
  inline-Alpine deploy image resolves it.

## [0.1.0-alpha.6] — 2026-05-25

Patch release on the `0.1.0-alpha` line — clears the next two blockers the
first AWS production deploy surfaced after `0.1.0-alpha.5`. No schema or API
changes.

### Fixed

- `deploy:production` batched all 23 `/axiaops/prod/platform/*` SSM parameter
  names into a single `aws ssm get-parameters --names …` call, but SSM
  `GetParameters` caps at 10 names per call — the deploy aborted with
  `ValidationException ... Member must have length less than or equal to 10`.
  Names are now fetched in chunks of 10 and the per-chunk responses merged
  back into one document, preserving the existing fail-loud check on missing
  parameters.

### Changed

- `deploy:production` now runs on a **pinned prebuilt deploy image**
  (`ci/deploy/Dockerfile`: `amazonlinux:2023` + official aws-cli v2 + docker
  CLI + jq + node) published by a manual `build:ci-deploy-image` job, instead
  of `docker:24` + a runtime `apk add aws-cli`. Alpine's packaged aws-cli
  (2.15.57) lacked the ECS Express Mode verbs
  (`update-/monitor-express-gateway-service`, GA Nov 2025) the deploy needs,
  and the apk install also hit a musl `libexpat`/`pyexpat` symbol skew. The
  pinned glibc image fixes both and makes the toolchain reproducible.
  (Supersedes the interim `--upgrade expat` workaround from `0.1.0-alpha.5`;
  see issue #102 for the durable follow-up.)

## [0.1.0-alpha.5] — 2026-05-25

Patch release on the `0.1.0-alpha` line — unblocks the first AWS production
deploy, which `0.1.0-alpha.4` could not complete. No schema or API changes.

### Fixed

- `deploy:production` now installs `aws-cli` with `apk add --no-cache
  --upgrade aws-cli jq expat`. On the frozen Alpine `docker:24` base the
  bundled `libexpat` was older than the `pyexpat` the current `aws-cli`
  package links against, so every `aws` invocation aborted with
  `XML_SetAllocTrackerActivationThreshold: symbol not found` —
  `aws sts get-caller-identity` and `aws ecr get-login-password` both died,
  and `docker login --password-stdin` then failed with a misleading
  `Cannot perform an interactive login from a non TTY device`. Upgrading
  `expat` in lockstep realigns it with `pyexpat`. (Durable follow-up: a
  pinned prebuilt deploy image with aws-cli v2 + docker-cli, tracked
  separately.)

## [0.1.0-alpha.4] — 2026-05-25

First cut deployed to **AWS production**. The headline is the production
deploy target moving off AWS App Runner onto **ECS Express Mode**, with the
service lifecycle now owned by Terraform in the sibling `axiaops/aws-infra`
repo. Still an internal alpha — no schema or public-API changes against
`0.1.0-alpha.3`.

### Added

- Manual `deploy:preview` button on `develop` pipelines — preview env can be
  brought up on demand from any develop commit without a tag.
- Auto-deploying integration environment on `develop` (its own dedicated host)
  for end-to-end exercise of the deploy path ahead of staging.

### Changed

- **Production deploy migrated from AWS App Runner to ECS Express Mode**
  (`deploy:production`). The job now wires the OIDC role, the S3 + CloudFront
  dashboard publish, and the ECS one-off migrate task, and is aligned with the
  `axiaops/aws-infra` Terraform contract. Express service lifecycle (create /
  update) is handed to Terraform rather than the CI job.
- AWS production Terraform extracted out of this repo into the sibling
  [`axiaops/aws-infra`](https://gitlab.com/axiaops/aws-infra) stack; this repo
  now carries only a pointer.
- Container images hardened: explicit `ca-certificates`, a `HEALTHCHECK`, and
  a tini init process. (The non-root `USER app` switch was reverted — it broke
  DNS resolution under the CI runner's daemon; tracked for a proper fix.)
- `docs/`: Redis → Valkey migration plan added ahead of the cache-backend
  swap across all envs.

### Fixed

- Dashboard `SERVICE_CONFIG` now styles the six previously-unmapped AWS
  services, so their cards render with the correct icon/label instead of the
  fallback.
- `deploy:production` now fails loudly when an SSM platform parameter is
  missing, instead of proceeding with an empty value.
- CI: the `docs:placeholder` job now compares against the merge request's
  target branch (`$CI_MERGE_REQUEST_TARGET_BRANCH_NAME`) instead of a
  hardcoded `develop`. A CHANGELOG-only `develop → main` release MR
  previously diffed develop against itself, produced no placeholder
  pipeline, and was blocked by the "pipelines must succeed" gate; it now
  gets its pipeline and can merge.

## [0.1.0-alpha.3] — 2026-05-21

Patch release on the `0.1.0-alpha` line — single deploy fix surfaced via
the License page on staging. No schema or API changes.

### Fixed

- Deploy compose files now set `APP_ENV` on both `api` and `ingestion`
  containers per environment (`staging`, `preview`, `demo`, plus
  `${DEPLOY_ENV}` for dev-1 / dev-2). The License page (Settings →
  License) and `GET /v1/version` were reporting `Env: development` on
  every deployed env because the API handler falls back to
  `"development"` when the var is unset
  (`services/api/internal/api/handler.go:534`). Same value also feeds
  the structured-log `env` slog attribute, so log filtering by env now
  works end-to-end.

## [0.1.0-alpha.2] — 2026-05-20

Second alpha cut. Internal dogfooding only (dev-1 / dev-2 / staging). No
breaking schema or API changes against `0.1.0-alpha.1`.

### Added

- Self-service display-name editing via `PATCH /v1/users/me` — closes #78.
  Includes a no-op-rename guard so a PATCH with the current name is a 200
  without writing to the DB or audit log.
- Audit log denormalises the actor's display name onto each row (migration
  `028_audit_actor_name`). Historical audit entries now survive the actor's
  rename or deletion.
- `docs/terraform-prod-design.md` (~2.3k lines) — production Terraform
  shape after three review passes. Terragrunt re-engaged as Alternative B
  with explicit revisit triggers.

### Changed

- **Dashboard navigation refactor.** Top nav consolidated to Vantage's
  shape (Overview / Connect / Audit primary; sub-nav for the rest).
  Settings moved off the top nav into the avatar menu, where the
  admin-affordances belong. Icons trialled and then dropped from nav
  surfaces — labels carry enough signal at this density.
- Avatar menu shows the user's first name instead of email; the trigger
  and dropdown no longer expose the address (cross-org name-disclosure
  posture matches the `M-9` invitation-preview pin).
- Role-onboarding (Connect) UX polish: widened Role ARN input, tightened
  placeholder, restored the concrete-example hint, renamed the external-ID
  prefix. `FEATURE_ROLE_AUTH` feature flag retired — the role tab is the
  default for everyone.
- `AXIAOPS_AWS_ACCOUNT_ID` now validated at boot, with a sensible default
  for on-prem envs.
- `docs/versioning.md` filled in release cadence, support window, and
  migration policy. Added the CHANGELOG link-rotation step.
- `Tasks.md` refreshed: 2.7.2/2.7.4/2.7.23 reconciled with landed work;
  2.7.3 rescoped to docker-compose only (Helm deferred until a real
  customer ask with buying motion).

### Removed

- `FEATURE_ROLE_AUTH` feature flag from the dashboard.

### Fixed

- `nginx` `real_ip` module now recovers the true client IP behind
  multi-hop proxies (App Runner + edge). `docs/httpip.md` and
  `services/dashboard/nginx.conf` reconciled with the actual topology;
  the anti-spoof claim tempered to match what `real_ip` can actually
  guarantee.
- `fix(ci)`: `deploy:demo` was running against the GitLab runner's
  Docker daemon instead of the demo host. `DEPLOY_HOST_IP` now points
  at the demo host as intended.

### Security

- **C-1**: shared-secret HMAC-SHA256 on the api → ingestion hop
  (`POST /scan`, `POST /v1/credentials/verify`, and the Redis queue
  envelope). New `services/shared/httpauth` package with `Sign`,
  `Verify`, `Middleware`, `MultiSecretMiddleware`, and
  `PassthroughWithWarning`. Soft-enforce → hard-enforce rollout knob
  (`INGESTION_HMAC_SOFT_ENFORCE`); multi-slot key rotation
  (`INGESTION_SHARED_SECRET_NEXT`); per-env Redis `requirepass`
  propagation; observability counters. Plan:
  `docs/c1-hmac-plan.md`.
- **M-7**: sessions-cap revocation folded into the mint transaction
  with a per-user advisory lock serialising concurrent mints. Closes
  the race where two near-simultaneous logins could exceed
  `SESSIONS_PER_USER_CAP`. Cap-failure errors are now
  structured-logged.
- **H-3**: `RequireHTTPS` middleware now exempts IPv6 loopback
  (`::1`), matching the IPv4 carve-out. SSO callbacks against local
  IPv6-bound dev servers no longer 400.

## [0.1.0-alpha.1] — 2026-05-16

First tagged release. Captures all work from the Phase 1 MVP baseline
(April 2026, see _[0.0.x] — pre-tagging baseline_ below) through Phase 2
(real AWS integration, observability, native auth + SSO, license verification),
plus the 2026-05-09 security-audit closeouts and the versioning / release
pipeline itself.

### Added

#### Authentication & identity

- Native cookie sessions with argon2id password hashes; first-run install
  flow via `POST /v1/auth/bootstrap` (single-use install token written to
  `/var/run/axiaops/initial_setup_token` mode 0600).
- `GET /v1/auth/bootstrap/state` probe so the dashboard auto-redirects
  `/login → /bootstrap` on fresh installs.
- Email invitations with OOB redemption URLs, cross-org membership for
  existing users, and invitation preview
  (`POST /v1/auth/invitations/preview`, `POST /v1/auth/invitations/redeem`).
- Multi-organization sessions: login picker (`/v1/auth/select-org`) and
  in-app org switcher (`/v1/auth/switch-org`); session-cap eviction policy
  via `SESSIONS_PER_USER_CAP`.
- OIDC SSO with per-connection JWKS, RS256 ID-token validation, `azp`
  enforcement on multi-aud tokens, email-blur discovery on login, JIT
  provisioning, RP-Initiated Logout, and `enforcement=required` blocking
  native-password sessions.
- Self-hosted license JWT verification (RS256) with embedded production
  public key, in-grace handling, and a Settings → License pane in the
  dashboard.
- Build-tag–gated `production` builds that strip `DEV_MODE` from the api
  and ingestion binaries; embedded dev fixture for default builds.
- GDPR right-to-erasure: `DELETE /v1/users/me` (with sole-owner guard) and
  `DELETE /v1/organizations/me`, plus audit-log anonymisation across orgs.
- Admin-issued password-reset tokens (`POST /v1/users/{id}/password-reset`);
  redemption revokes every live session for that user.
- RBAC Phase 1: role tiers (`owner` / `admin` / `member` / `viewer`),
  permission gates on every protected route, and the dashboard memberships
  UI.

#### Detection & analyzer

- Strict validation on cost and usage records at the analyzer boundary;
  golden-file regression harness under
  `services/shared/analyzer/testdata/golden/`.
- API-only detection rules for unattached EBS volumes, orphaned snapshots,
  long-stopped EC2 (>30 days), unused AMIs, never-expiring CloudWatch log
  groups, orphaned RDS snapshots, stale ECR images, and unused Secrets
  Manager secrets.
- Tier 2 CloudWatch-based detections for CloudFront, Kinesis, and S3 with
  request metrics; additional services tracked in
  `docs/tier2_detections_status.md`.
- Scheduled auto-scan: per-account `scan_interval_hours`, background ticker
  that fires due scans, and stuck-scan recovery.

#### Dashboard

- Mobile-responsive layouts across every screen (navbar drawer, overview,
  settings, cloud accounts, audit, trend, detail, onboarding).
- New AxiaOps logo and favicon; theme system migrated to CSS custom
  properties; dark-mode plumbing.
- In-app restore flow with bulk-restore in the Hidden tab; long-tail
  collapse with Pareto 80% marker.
- Friendly error pages (404 / 500 / 503 / maintenance) and a
  `DestructiveConfirm` modal replacing `window.confirm`.
- Vitest + Testing Library scaffolding for frontend unit tests.

#### Audit & observability

- Per-org audit log (`GET /v1/audit`) with cursor pagination, filter UI
  (user, resource, action, time window), and DB-side anonymisation hooks.
- Prometheus metrics for HTTP, database, AWS API, and scan lifecycle;
  `/metrics` exposed via `observability.MetricsHandler()` (merges the
  default gatherer with the package-private registry).
- Structured `log/slog` JSON logging with `service`, `env`, `version`, and
  `commit` auto-attached.

#### Platform

- `cache.Cache` interface with Redis and in-memory implementations;
  backend selected by `REDIS_URL`.
- `queue.Queue` interface with Redis (LPUSH / BRPOP) and synchronous-HTTP
  fallback; backs the scan worker loop in ingestion.
- JWKS caching for OIDC discovery and per-(org, user) request rate
  limiting (advertised via `X-RateLimit-Limit` / `-Remaining` / `-Reset`
  response headers), both built on `cache.Cache`.
- Cache hit / miss / latency metrics exposed via the `observability`
  package.

#### Release pipeline

- Tag-only production deploys gated on semver tags
  (`X.Y.Z[-PRERELEASE.N]`).
- Manual `deploy:demo` job; per-env `PUBLIC_HOST` / `INTERNAL_DNS` plumbing.
- `SET search_path` lint gate on migrations
  (`scripts/check-migration-search-path.sh`).
- Versioning conventions (`docs/versioning.md`) covering tag rules,
  `develop → main` promotion flow, and the tag-only-staging decision
  point.

### Changed

- Migrated from Kinde-hosted auth to self-hosted native auth + OIDC SSO;
  dropped the `kinde_*` columns from `users` and renamed `kinde_sub` →
  `external_id` (migration 024).
- Migrations now record every event into `axiaops.migration_history`.
- Dashboard theme tokens migrated from hardcoded hex values to CSS custom
  properties.

### Security

Closed the 2026-05-09 internal audit findings:

- **C-2** — removed the committed `ENCRYPTION_KEY` fallback from deploy
  manifests.
- **C-3** — single-seam client-IP extraction; reject spoofed
  `X-Forwarded-For`.
- **H-3** — reject non-HTTPS OIDC discovery / metadata URLs.
- **H-4** — global request body cap; disallow unknown JSON fields.
- **H-5** — CSP, HSTS, and `X-Frame-Options` on the dashboard nginx.
- **M-1** — clear `BOOTSTRAP_INSTALL_TOKEN` env post-consume.
- **M-2** — atomic GETDEL on SSO state-token consumption.
- **M-3** — warn on wildcard `CORS_ORIGIN` outside `DEV_MODE`;
  `CORS_ORIGIN` plumbed through deploy manifests.
- **M-4 / M-5** — per-IP rate limiting on public auth probes
  (`/auth/login`, `/auth/select-org`, invitation preview).
- **M-6** — require matching `azp` on multi-aud ID tokens.
- **M-9** — strip `existing_user_name` from invitation preview
  (cross-org name-disclosure pin).

Also landed:

- OIDC RP-Initiated Logout (`logout_resolver`) so dashboard logout
  invalidates the IdP session.
- Open-redirect defence-in-depth on OIDC `return_to`.
- Org-enumeration and domain-confusion pins on `/v1/sso/discover`.
- Strict CSP on the dashboard with externalised inline scripts.
- C-1 ingestion HMAC plan documented (implementation pending; see
  `docs/c1-hmac-plan.md`).

## [0.0.x] — pre-tagging baseline (April 2026)

History before the first tag. Phase 1 MVP delivered:

- Two-service split (API on `:8080`, ingestion on `:8081`) sharing the
  `services/shared/` Go module.
- PostgreSQL 16 with Row-Level Security enforced via
  `app.organization_id`.
- Real AWS Cost Explorer + CloudWatch ingestion with AES-256-GCM–encrypted
  account secrets.
- Initial zombie-detection rules for EC2, RDS, Lambda, ELB, VPC NAT, and
  EIP.
- React + Vite dashboard with the core overview, trend, accounts, and
  detail screens.
- Docker-compose dev / staging stacks; LocalStack fixture seeding for
  offline cost data.

Reconstruct the full Phase 1 history via
`git log 0.1.0-alpha.1 --no-merges` once the tag is fetched.

[Unreleased]: https://github.com/axiaops-io/axiaops/compare/0.3.0-alpha.1...main
[0.3.0-alpha.7]: https://github.com/axiaops-io/axiaops/tree/0.3.0-alpha.7
[0.3.0-alpha.6]: https://github.com/axiaops-io/axiaops/tree/0.3.0-alpha.6
[0.3.0-alpha.5]: https://github.com/axiaops-io/axiaops/tree/0.3.0-alpha.5
[0.3.0-alpha.4]: https://github.com/axiaops-io/axiaops/tree/0.3.0-alpha.4
[0.3.0-alpha.3]: https://github.com/axiaops-io/axiaops/tree/0.3.0-alpha.3
[0.3.0-alpha.2]: https://github.com/axiaops-io/axiaops/tree/0.3.0-alpha.2
[0.3.0-alpha.1]: https://github.com/axiaops-io/axiaops/tree/0.3.0-alpha.1
[0.2.0-beta.9]: https://github.com/axiaops-io/axiaops/tree/0.2.0-beta.9
[0.1.0-alpha.32]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.32
[0.1.0-alpha.31]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.31
[0.1.0-alpha.30]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.30
[0.1.0-alpha.29]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.29
[0.1.0-alpha.28]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.28
[0.1.0-alpha.27]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.27
[0.1.0-alpha.26]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.26
[0.1.0-alpha.25]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.25
[0.1.0-alpha.24]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.24
[0.1.0-alpha.23]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.23
[0.1.0-alpha.22]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.22
[0.1.0-alpha.21]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.21
[0.1.0-alpha.20]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.20
[0.1.0-alpha.19]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.19
[0.1.0-alpha.18]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.18
[0.1.0-alpha.17]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.17
[0.1.0-alpha.16]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.16
[0.1.0-alpha.15]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.15
[0.1.0-alpha.14]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.14
[0.1.0-alpha.13]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.13
[0.1.0-alpha.12]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.12
[0.1.0-alpha.11]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.11
[0.1.0-alpha.10]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.10
[0.1.0-alpha.9]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.9
[0.1.0-alpha.7]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.7
[0.1.0-alpha.6]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.6
[0.1.0-alpha.5]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.5
[0.1.0-alpha.4]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.4
[0.1.0-alpha.3]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.3
[0.1.0-alpha.2]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.2
[0.1.0-alpha.1]: https://github.com/axiaops-io/axiaops/tree/0.1.0-alpha.1
