# Security Policy

## Reporting a Vulnerability

Do not open a public issue for an unpatched vulnerability. Use GitHub's private vulnerability reporting for this repository and include:

- Affected version or commit
- Impact and reproduction steps
- Suggested remediation (if available)

Do not include real passwords, access/refresh tokens, API keys, signing keys, database credentials, or production configuration data in reports.

Maintainers aim to acknowledge complete reports within 5 business days and coordinate public disclosure once a fix is released.

## Supported Versions

Until `v1.0.0`, only the latest commit on the default branch is supported.

## Operational Security

Deployers are responsible for TLS termination, private database/Redis/S3 networking, secret management, backups, and ingress rate/size limits. See [docs/security.md](docs/security.md) and [docs/deployment.md](docs/deployment.md) before exposing Kirby to production traffic.
