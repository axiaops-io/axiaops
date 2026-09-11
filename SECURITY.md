# Security Policy

AxiaOps is self-hosted software that requests read-only (or role-based,
cross-account) access to your AWS billing and resource data. We take
vulnerabilities in it seriously — please report them privately, not as a
public GitHub issue.

## Supported versions

AxiaOps is pre-1.0. Only the latest `0.Y.x` line receives security fixes —
see [`docs/DEVELOPER_GUIDE.md` § 8](docs/DEVELOPER_GUIDE.md) for the full
versioning policy. There is no long-term support for older `0.Y` lines.

Once `1.0.0` ships, this section will be updated with a real support
window.

## Reporting a vulnerability

Preferred: use GitHub's [private vulnerability
reporting](https://github.com/axiaops-io/axiaops/security/advisories/new)
for this repository (Security tab → "Report a vulnerability"). This opens a
private advisory visible only to maintainers until a fix is ready.

If that isn't available to you, email **ahmed@axiaops.io** with:

- A description of the vulnerability and its impact
- Steps to reproduce (a minimal repro is very helpful)
- The affected version/commit

Please don't open a public issue or PR for a security report before a fix
is available — this gives self-hosted operators time to patch before the
issue is public.

## What's in scope

- The `api`, `ingestion`, and `dashboard` services in this repository
- The Helm chart (`deploy/helm/axiaops/`) and Terraform module
  (`terraform/`)
- Authentication, session handling, encryption at rest, and the
  cross-account IAM role trust boundary (`sts:AssumeRole` + `ExternalId`)
- Multi-tenant isolation (Postgres Row-Level Security, `organization_id`
  scoping)

Out of scope: vulnerabilities in third-party dependencies without a
demonstrated AxiaOps-specific impact (report those upstream instead), and
issues that require an attacker to already have admin access to your own
AxiaOps deployment or database.

## Response expectations

This is currently maintained by a small team, so response times aren't
formally SLA'd yet — we'll acknowledge reports as quickly as we can and
keep you updated as a fix is developed. A CVE or public advisory will be
published once a fix is released, crediting the reporter unless they ask
otherwise.
