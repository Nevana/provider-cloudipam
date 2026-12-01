# Security policy

## Reporting a vulnerability

Do not open a public issue. Report privately through GitHub:
**Security → Report a vulnerability** on this repository.

Include the affected version, steps to reproduce, and the impact. Expect an
acknowledgement within a few days.

## Supported versions

Only the latest release and `main` receive security fixes.

## Design notes

- API tokens are read from Secrets (or the provider's environment or files for a
  ClusterProviderConfig) and are never logged or written to a status.
- A namespaced ProviderConfig can only read Secrets from its own namespace.
- Service account tokens are only written to the connection Secret of their
  managed resource.
- The runtime image is distroless and runs as a non-root user; releases are
  signed with cosign.
