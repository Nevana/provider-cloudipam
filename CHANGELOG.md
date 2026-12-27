# Changelog

Notable changes per release. The project follows [Semantic Versioning](https://semver.org/); while the APIs are
`v1alpha1` a minor release may contain breaking changes, which are listed under **BREAKING CHANGES**.

## 0.1.0-alpha.2 (2026-12-27)

SECURITY:

* Limit the size of server answers. A namespace that may create a `ProviderConfig` could point the provider at a
  server whose answers used up its memory, and stop it for all namespaces.

ENHANCEMENTS:

* Update crossplane-runtime to 2.5.1 and other dependencies.

## 0.1.0-alpha.1 (2026-12-22)

First public release, an alpha: anything may still change before 0.1.0.

FEATURES:

* Managed resources for the whole cloudipam API covered by the Terraform provider: `Org`, `Block`, `Stage`,
  `Subnetwork`, `SecondaryRange`, `Hyperscaler`, `StageType`, `SubnetType`, `Role`, `Group`, `ServiceAccount`,
  `ServiceAccountToken`, `IdentityProvider` and `Settings`, all namespaced (Crossplane v2).
* `ProviderConfig` (namespaced, Secret only, own namespace) and `ClusterProviderConfig`, with private CA,
  request timeout and retries.
* Cross-resource references and selectors along the hierarchy and to the catalogs.
* Allocation with `prefixLength`; revision-guarded updates (`If-Match`); late initialization; recovery of
  interrupted creates by name.
* Service account tokens are published to connection Secrets and recreated when they expire or are revoked.
* Management policies (observe only replaces the Terraform data sources), safe-start, change logs, metrics.
* CEL validation of required, exclusive and immutable fields; CRD and example validation in CI.
* Signed multi-platform packages on ghcr.io.
* The runtime image carries the license texts of the third-party code compiled into it, in `/licenses`.
