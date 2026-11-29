# Stability & Compatibility Policy

What AxiaOps promises not to break from `1.0.0` onward, what it doesn't, and how
change is announced. This is what a self-hoster is relying on when they upgrade.

> **Status: draft for 1.0.** Until `1.0.0` is tagged, AxiaOps is `0.Y.Z` and none
> of this is binding — see [`DEVELOPER_GUIDE.md` § 8](DEVELOPER_GUIDE.md#8-versioning--releases)
> for the pre-1.0 rules. Once `1.0.0` ships, this document is the contract.

## 1. Versioning

[Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html). From `1.0.0`:

| Bump | Means | Examples |
|---|---|---|
| **Patch** `1.0.Z` | Bug fixes only. Always safe. | Fix a wrong cost figure, fix a crash. |
| **Minor** `1.Y.0` | Backwards-compatible additions, and deprecations. | New endpoint, new optional field, new Helm value, new detection rule, additive migration. |
| **Major** `X.0.0` | Anything that breaks a **stable surface** (§ 2). | Remove or rename an endpoint, response field or Helm value. |

Every release is described in [`CHANGELOG.md`](../CHANGELOG.md) under Added /
Changed / Deprecated / Removed / Fixed / Security. A breaking change can only
appear under a new major version.

## 2. What is stable

These are covered by the promise. Within a major version they only change in
backwards-compatible ways.

**REST API (`/v1`).** The paths, methods, request parameters, response fields
(name, type, meaning) and status codes of the endpoints listed in
[`services/api/CLAUDE.md`](../services/api/CLAUDE.md) that the dashboard and
integrators use: accounts, zombies, resources, summary, trend, costs, dismissals,
audit, memberships/invitations, channels, export, and the auth endpoints.
- *Compatible (minor):* adding an endpoint, an optional request field, or a
  response field. Clients must ignore response fields they don't recognise.
- *Breaking (major):* removing or renaming anything above, changing a field's
  type or meaning, making an optional field required, tightening validation so
  previously-valid requests fail.
- Error responses keep their **HTTP status code**. The body is *not* uniformly
  structured today (many errors are plain text), so only the machine-readable
  codes that the endpoint table names — e.g. `invalid_credentials`,
  `not_a_member`, `email_taken`, `sso_required` — are stable. Never match on
  error message text.

**Helm chart (`deploy/helm/axiaops`).** The shape and meaning of `values.yaml`:
existing keys keep their name, type and default behaviour. New keys must be
optional with a safe default. Chart `version` follows the app's SemVer
(`appVersion` = the app release).

**Configuration.** Environment variable names and their meaning, for the api,
ingestion and migrate services (the tables in each service's `CLAUDE.md`), and the
`deploy/docker` Compose files' variables. A variable is never repurposed; it is
deprecated and later removed in a major.

**Database upgrades.** You can upgrade from any `1.x` release directly to a later
`1.y` (skipping minors is supported). This rests on the migration contract
([`DEVELOPER_GUIDE.md` § 8](DEVELOPER_GUIDE.md#8-versioning--releases)): released
migrations are never edited or deleted, renames/drops take two releases, and
production downgrade means "restore from backup". Schema internals (table and
column names) are **not** an API — see § 3.

**Persisted identifiers.** Audit-log action names (`sso_login_succeeded`, …) and
the names of exported fields in `GET /v1/export` are append-only: new ones may be
added, existing ones are not renamed.

## 3. What is *not* covered

May change in any release, noted in the CHANGELOG but not a breaking change:

- **The dashboard UI** — layout, copy, navigation, styling. (Its URLs for
  detail pages are best-effort; bookmark at your own risk.)
- **Detection behaviour** — which resources are flagged and their estimated
  cost. Rules are added, thresholds tuned and pricing rates updated
  ([`rates.yml`](../services/shared/pricing/rates.yml)) in minor releases. The
  *shape* of a zombie record is stable; the set of zombies you get is not.
- **Internal interfaces** — the api → ingestion HTTP/queue protocol (`POST /scan`,
  `/v1/credentials/verify`, the Redis envelope), the Go packages (`axiaops.io/*`
  are not a public library), container internals, and direct database access.
  Deploy the three services from the same release.
- **Prometheus metrics and log lines** — names are kept stable where practical
  (see [`OBSERVABILITY.md`](OBSERVABILITY.md)) but may change in a minor release
  with a CHANGELOG note, so alert on them knowing that.
- **Pre-release and unreleased builds** (`-alpha`, `-beta`, `-rc`, `main-<sha>`
  images) and anything marked experimental.

## 4. Deprecation

Nothing stable is removed without warning:

1. **Deprecate in a minor release** — the CHANGELOG lists it under *Deprecated*
   with the replacement, and the docs say so. It keeps working unchanged.
2. **Remove no earlier than the next major release**, and no sooner than one
   full minor release after the deprecation.

Security fixes are the one exception: if a stable behaviour is itself the
vulnerability, it may change in a patch or minor release; the advisory and
CHANGELOG will say exactly what changed.

## 5. Support window

Only the **latest minor** (`1.Y.x`) receives fixes, including security fixes —
upgrading within a major is designed to be safe (§ 2), so there are no
long-term-support branches. When `2.0.0` ships, the last `1.Y` line gets security
fixes for a further 6 months. [`SECURITY.md`](../SECURITY.md) tracks this.

## 6. Upgrading across majors

Upgrade to the **latest `1.x`** first, clear every item under *Deprecated* in the
CHANGELOG, then move to `2.0.0`. Major release notes include an upgrade guide and
call out any migration that needs an operator runbook step.
