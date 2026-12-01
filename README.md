# provider-cloud-ipam

[![ci](https://github.com/Nevana/provider-cloud-ipam/actions/workflows/ci.yml/badge.svg)](https://github.com/Nevana/provider-cloud-ipam/actions/workflows/ci.yml)
[![license](https://img.shields.io/github/license/Nevana/provider-cloud-ipam)](LICENSE)

A [Crossplane](https://crossplane.io) provider for [cloud-ipam](https://github.com/Nevana/cloudIPAM). It manages
the address hierarchy (orgs, blocks, stages, subnetworks, secondary ranges), the catalogs and IAM objects as
Kubernetes resources, and lets the server pick free ranges. It is the Crossplane counterpart of
[terraform-provider-cloud-ipam](https://github.com/Nevana/terraform-provider-cloud-ipam) and covers the same objects.

```yaml
apiVersion: ipam.cloudipam.nevana.github.io/v1alpha1
kind: Subnetwork
metadata:
  name: checkout
  namespace: team-a
spec:
  forProvider:
    stageIdRef:
      name: prod          # a Stage in the same namespace
    name: checkout
    subnetType: internal
    prefixLength: 24      # the server picks a free /24; see status.atProvider.cidr
```

## Contents

- [Install](#install)
- [Configure](#configure)
- [Resources](#resources)
- [How it works](#how-it-works)
- [Coming from the Terraform provider](#coming-from-the-terraform-provider)
- [Development](#development)

## Install

The provider needs Crossplane v2. Its managed resources are namespaced.

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-cloud-ipam
spec:
  package: ghcr.io/nevana/provider-cloud-ipam:v0.1.0
```

The package is private while the repository is: give the cluster a pull secret with `spec.packagePullSecrets`.
Releases are signed with cosign (keyless, GitHub Actions OIDC):

```sh
cosign verify ghcr.io/nevana/provider-cloud-ipam:v0.1.0 \
  --certificate-identity-regexp 'https://github.com/Nevana/provider-cloud-ipam/.github/workflows/release.yml@.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

## Configure

Create an API token in cloud-ipam (a service account token is best: **IAM → Service accounts**), store it in a
Secret and point a config at the server:

```sh
kubectl -n crossplane-system create secret generic cloud-ipam-token --from-literal=token=ipam_t_...
```

```yaml
apiVersion: cloudipam.nevana.github.io/v1alpha1
kind: ClusterProviderConfig
metadata:
  name: default            # used by every managed resource without spec.providerConfigRef
spec:
  url: https://ipam.example.com
  credentials:
    source: Secret
    secretRef: {namespace: crossplane-system, name: cloud-ipam-token, key: token}
```

| Field | Meaning |
| --- | --- |
| `url` | Base URL, `http://` or `https://`. |
| `credentials` | The token: `Secret` (`secretRef`), `Environment` (`env.name`) or `Filesystem` (`fs.path`). |
| `tls.caCertSecretRef` | Secret key with the PEM of a private CA; added to the system roots. |
| `tls.insecureSkipVerify` | Skip certificate checks. Exposes the token to anyone in the path; use a CA instead. |
| `requestTimeout` | Timeout of one request, default `30s`. |
| `maxRetries` | Retries of network errors, 429, 502, 503 and 504 (a POST only on 429 and 503), default 2. Honours `Retry-After`. |

A namespaced **ProviderConfig** gives one namespace its own server or token
([example](examples/providerconfig/providerconfig.yaml)). It may only read its token from a Secret, and always
from its own namespace, whatever `secretRef.namespace` says, so a team cannot use the provider to read another
namespace's Secrets or the provider's environment. Select it with
`spec.providerConfigRef: {kind: ProviderConfig, name: ...}`.

The provider checks the URL, the token and the server version (at least 0.1.0) when it first uses a config and
every 10 minutes (`--server-check-interval`); a failure shows on the managed resources' `Synced` condition.

Which permissions the token needs follows from the objects you manage: the hierarchy needs grants on the
objects (for example `roles/ipam.allocator` on a stage to allocate subnetworks), the catalogs and settings an
admin, the IAM objects a super admin.

## Resources

All resources are `v1alpha1` and namespaced. Every kind has an example in [`examples/`](examples).

| Group | Kind | External name | References |
| --- | --- | --- | --- |
| `ipam.cloudipam.nevana.github.io` | `Org` | UUID (server-assigned) | `hyperscalerRef` → Hyperscaler |
| | `Block` | UUID | `orgIdRef` → Org |
| | `Stage` | UUID | `blockIdRef` → Block, `stageTypeRef` → StageType |
| | `Subnetwork` | UUID | `stageIdRef` → Stage, `subnetTypeRef` → SubnetType |
| | `SecondaryRange` | UUID | `subnetworkIdRef` → Subnetwork |
| `catalog.cloudipam.nevana.github.io` | `Hyperscaler` | slug = `metadata.name` | |
| | `StageType` | slug = `metadata.name` | |
| | `SubnetType` | slug = `metadata.name` | |
| `iam.cloudipam.nevana.github.io` | `Role` | role name = `metadata.name` (id `roles/custom.<name>`) | |
| | `Group` | UUID | |
| | `ServiceAccount` | UUID | |
| | `ServiceAccountToken` | token id | `serviceAccountIdRef` → ServiceAccount |
| | `IdentityProvider` | provider id = `metadata.name` | |
| `admin.cloudipam.nevana.github.io` | `Settings` | (single object per server) | |

`kubectl get cloudipam` lists all of them; `kubectl explain subnetwork.spec.forProvider` describes every field.

## How it works

**References.** `…Ref` fields name an object in the same namespace (or `…Selector` picks one by labels); the
provider copies its external name into the field, for example the org's UUID into `orgId`. The child waits
until the parent is ready.

**Allocation.** `Stage` and `Subnetwork` take `cidr` or `prefixLength`, not both. With `prefixLength` the
server allocates the lowest free range on create; it shows in `status.atProvider.cidr` and stays out of the spec.
`prefixLength` cannot change afterwards; `cidr` changes in place (the server refuses one that would orphan a
child or overlap a sibling).

**Drift and late initialization.** Every poll (`--poll`, default 1m) compares the fields you set with the
server and patches the differences, guarded by the object's revision (`If-Match`): a change made meanwhile by
someone else is never overwritten blindly; the next poll sees it. Fields you leave out are not managed; values
the server chose are copied into the spec (late initialization) so later changes on the server show as drift.

**Finding objects again.** The hierarchy, groups and service accounts are looked up by name within their parent
when the external name is missing, so a create that was interrupted before the UUID was saved is picked up
instead of failing with "name taken". Several matches are an error, never a guess.

**Observe only.** Set `spec.managementPolicies: ["Observe"]` and the external name to read an existing object
without managing it ([example](examples/ipam/observe-existing-org.yaml)); this replaces the Terraform data
sources. Other management policies (for example without `Delete`, to orphan on delete) work as usual.

**Deletion.** Deleting a managed resource deletes the object. `recursiveDelete: true` on orgs, blocks and stages
also deletes their children; without it the server refuses while children exist. `deletionProtection: true`
makes the server refuse. Deleting `Settings` leaves the server's settings as they are.

**Secrets.** A `ServiceAccountToken` writes the token and the server URL to the Secret named in
`spec.writeConnectionSecretToRef` (keys `token` and `url`). The token is never in the status. A token that
expired or was revoked is created again and the Secret updated: rotate a token by deleting the managed resource.
Identity provider client secrets and log export keys never pass through Kubernetes: those fields name
environment variables on the cloud-ipam server.

**Compositions.** [`examples/composition`](examples/composition) offers teams a `SubnetAllocation` API built on
`Subnetwork`.

## Coming from the Terraform provider

| Terraform | Crossplane |
| --- | --- |
| `cloudipam_<type>` resource | Kind of the table above, fields in camelCase under `spec.forProvider` |
| Provider block | `ClusterProviderConfig` / `ProviderConfig` |
| Data sources (`cloudipam_org`, …) | The same kind with `managementPolicies: ["Observe"]` |
| `tofu import` | Set the `crossplane.io/external-name` annotation |
| `cloudipam_next_available`, `cloudipam_lookup` | Not offered: allocate with `prefixLength`, look up in the cloud-ipam UI or API |
| `timeouts` block | Not needed: reconciles are short and retried |
| `token` attribute of `cloudipam_service_account_token` (in the state) | Connection Secret |
| Unsetting `description` clears it | Unset means "not managed"; set `""` to clear |

## Development

You need Go (see `go.mod`; `make` downloads it) and, for `make xpkg`, Docker.

```sh
make generate   # after changing apis/: CRD wrappers, deepcopy, method sets, package/crds
make test       # unit tests and CRD validation against a real API server (envtest)
make lint
make e2e        # the provider binary against envtest and a real cloud-ipam (CLOUD_IPAM_URL, CLOUD_IPAM_TOKEN)
make run        # run out of cluster against the current kubectl context
make xpkg       # build the runtime image and the Crossplane package
```

See [CONTRIBUTING.md](CONTRIBUTING.md), the [Code of Conduct](CODE_OF_CONDUCT.md), the
[security policy](SECURITY.md) and the [changelog](CHANGELOG.md).

## License

[Apache 2.0](LICENSE).
