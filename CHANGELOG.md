# Changelog

Notable changes per release. The project follows [Semantic Versioning](https://semver.org/); while the APIs are
`v1alpha1` a minor release may contain breaking changes, which are listed under **BREAKING CHANGES**.

## Unreleased

FEATURES:

* `Webhook` manages one target for alerts and changes: Slack, Teams, a signed JSON webhook or email. URLs and signing
  secrets stay on the server.

## 0.1.0-alpha.3 (2026-12-28)

BREAKING CHANGES:

* A new `Stage` without `name` is called like `metadata.name`, not like its stage type. Existing stages keep their name.
* An object that has the name you ask for is no longer taken over. The managed resource shows `Synced=False` with its
  id; set `crossplane.io/external-name` to that id to manage it.
* `ServiceAccountToken` needs `writeConnectionSecretToRef`, unless it is only observed.
* A redirect from the server is an error. Before, a create, change or delete could get lost and still look successful.
  Set `url` to the address of cloudipam itself.

FEATURES:

* `IAMMember` grants one role to one service account, group or user on one node.
* `User` creates or finds a user; `Group` can name users in `memberRefs`. Creating a local user needs cloudipam
  0.1.0-alpha.6 or newer.
* `Group` has `mappings` from groups of an identity provider.
* `IdentityProvider` supports all kinds of the server: `okta`, `auth0`, `keycloak`, `oidc` and `gitlab` are new.
* `ServiceAccountToken` has `renewBeforeDays`, which replaces a token before it expires.
* Blocks and stages show how full they are in `status.atProvider.capacity` and in the column `USED`.
* `Settings` has `inviteValidHours` (needs cloudipam 0.1.0-alpha.6 or newer) and `dashboardDefaultLayout`.

ENHANCEMENTS:

* An error lists every field the server refused, the objects a range is in conflict with and what was not found.
* An empty text in `Settings` clears the setting.
* Releases carry a build provenance and an SBOM, and are built with pinned tools.
* The docs explain how to [separate teams](docs/configuration.md#separate-teams) and how to run
  [many resources](docs/configuration.md#many-resources).

BUG FIXES:

* An object deleted on the server is created again when the token is not a super admin, and its managed resource can be
  deleted.
* An interrupted create of a stage recovers by itself.
* A new parent or `prefixLength`, which the server cannot apply, gives `Synced=False` instead of no reaction.
* Another spelling of a `cidr` or a domain no longer causes an update at every check.
* A token whose connection Secret is lost is revoked and replaced.
* Empty `members`, `allowedDomains` and `labels` are kept, so they clear the value on the server.
* A setting that the server does not return is an error instead of looking up to date.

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
