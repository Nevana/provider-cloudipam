# Configuration

This page describes how the provider connects to cloudipam: the server, the token, TLS, access per
namespace and the settings for many resources.

## ClusterProviderConfig

A `ClusterProviderConfig` serves managed resources in every namespace. The one named `default` is used by every
managed resource that does not set `spec.providerConfigRef`.

```yaml
apiVersion: cloudipam.dev/v1alpha1
kind: ClusterProviderConfig
metadata:
  name: default            # used by every managed resource without spec.providerConfigRef
spec:
  url: https://ipam.example.com
  credentials:
    source: Secret
    secretRef: {namespace: crossplane-system, name: cloudipam-token, key: token}
```

## Fields

| Field | Meaning |
| --- | --- |
| `url` | Base URL. Use `https://`: with `http://` the token crosses the network unencrypted. Redirects are an error, not followed. |
| `credentials` | The token: `Secret` (`secretRef`), `Environment` (`env.name`) or `Filesystem` (`fs.path`). |
| `tls.caCertSecretRef` | Secret key with the PEM of a private CA; added to the system roots. |
| `tls.insecureSkipVerify` | Skip certificate checks. Exposes the token to anyone in the path; use a CA instead. |
| `requestTimeout` | Timeout of one request, default `30s`. |
| `maxRetries` | Retries of network errors, 429, 502, 503 and 504 (a POST only on 429 and 503), default 2. Honours `Retry-After`. |

## ProviderConfig for one namespace

A namespaced **ProviderConfig** gives one namespace its own server or token
([example](../examples/providerconfig/providerconfig.yaml)). It may only read its token from a Secret, and always from
its own namespace, whatever `secretRef.namespace` says, so a team cannot use the provider to read another namespace's
Secrets or the provider's environment. Select it with `spec.providerConfigRef: {kind: ProviderConfig, name: ...}`.

## Separate teams

A `ClusterProviderConfig` serves every namespace, under any name. Whoever may create managed resources in a namespace
acts with its token, on everything the token may do. With a super admin token that includes `ServiceAccountToken`,
`IAMMember` and `Settings`. So decide per cluster:

| Setup | Fits when |
| --- | --- |
| One `ClusterProviderConfig` whose token has only the roles all teams may use, for example `roles/ipam.allocator` on the stages they share | teams trust each other, or get their networks through a composition and create no managed resources themselves |
| A [`ProviderConfig`](#providerconfig-for-one-namespace) per namespace, each with the token of its own service account, and no `ClusterProviderConfig` | teams must not touch each other's networks |

cloudipam checks the token, so its roles are the boundary between teams. An [`IAMMember`](../examples/iam/iammember.yaml)
grants them. Keep the super admin token for users, tokens and settings in a `ProviderConfig` in the namespace of the
platform team. A `ProviderConfig` reads its token from its own namespace, so a token made there has to be copied to the
team, and managed resources that use it set `spec.providerConfigRef`.

**RBAC.** Give a team only the kinds it needs. In [this example](../examples/separate-teams/rbac.yaml) a team manages
subnetworks and secondary ranges, but nothing from the groups `iam`, `admin` and `catalog` and no provider configs. Do
not bind `crossplane-edit` or `crossplane-admin` to teams: Crossplane adds every kind of every provider to them.

**A stage of another team.** References can name an object in another namespace. A team can take a subnetwork from a
stage that the platform team manages ([example](../examples/separate-teams/subnetwork.yaml)):

```yaml
spec:
  forProvider:
    stageIdRef:
      name: prod
      namespace: platform
```

The team needs no Kubernetes access to the namespace `platform`. The reference is a convenience, not a permission: the
team's token still needs `roles/ipam.allocator` on the stage, and the team could name the stage by its id as well.

**Network.** Whoever may create a `ProviderConfig` chooses the address the provider connects to.
[This NetworkPolicy](../examples/separate-teams/networkpolicy.yaml) lets the provider reach only DNS, the API server and
cloudipam. Your network plugin must support policies for outgoing traffic.

## Server check

The provider checks the URL, the token and the server version (at least 0.1.0-alpha.1) when it first uses a config and every
10 minutes (`--server-check-interval`); a failure shows on the managed resources' `Synced` condition.

## Permissions of the token

Which permissions the token needs follows from the objects you manage: the hierarchy needs grants on the objects (for
example `roles/ipam.allocator` on a stage to allocate subnetworks), the catalogs and settings an admin, the IAM
objects a super admin. The roles are described in [permissions and
roles](https://github.com/Nevana/cloudipam/blob/main/docs/reference/permissions-and-roles.md).

## Provider flags

Set them as container arguments through a
[DeploymentRuntimeConfig](https://docs.crossplane.io/latest/packages/providers/#runtime-configuration).

| Flag | Default | Meaning |
| --- | --- | --- |
| `--poll` | `1m` | How often each resource is compared with the server |
| `--sync` | `1h` | How often all resources are checked again |
| `--max-reconcile-rate` | `10` | Most checks per second, over all resources |
| `--server-check-interval` | `10m` | How often the URL, token and server version are checked |
| `--leader-election` | `false` | Needed when you run more than one replica |
| `--debug` | `false` | Debug logging |

## Many resources

One check of a managed resource is one request to cloudipam. Two limits decide how often each resource can be checked:

- `--max-reconcile-rate`: 10 checks per second by default, for all resources together. Beyond 600 resources one round
  takes longer than the `--poll` of one minute. Checks only become less frequent, nothing fails.
- The server's rate limits: `IPAM_RATE_LIMIT_PRINCIPAL` (20 requests per second for one token) and `IPAM_RATE_LIMIT_IP`
  (50 per second for one client address). A write counts as five requests. Beyond the limit resources show
  `Synced=False` with a `429` until a later check succeeds.

So `--max-reconcile-rate` should be at least the number of resources divided by `--poll` in seconds, and stay below the
server's limits with room for writes. These values were measured with subnetworks and one token:

| Resources | Flags | Server limits | Requests per second | Each resource is checked every |
| --- | --- | --- | --- | --- |
| 500 | defaults | defaults | 8 | 1 minute |
| 2000 | defaults | defaults | 10 | 3.5 minutes |
| 2000 | `--poll=4m` | defaults | 8 | 4 minutes |
| 2000 | `--max-reconcile-rate=40` | defaults | 20, and many `429` | not regularly |
| 2000 | `--max-reconcile-rate=40` | raised | 34 | 1 minute |
| 5000 | `--poll=10m` | defaults | 8 | 10 minutes |
| 5000 | `--max-reconcile-rate=100` | raised | 87 | 1 minute |

A longer `--poll` is the simple way: a change to a managed resource still reaches the server at once, only changes made
on the server are noticed later. To keep one minute, raise the flag and both limits of the server, for example to
`IPAM_RATE_LIMIT_PRINCIPAL=150/s,300` and `IPAM_RATE_LIMIT_IP=150/s,300`, which were used above. With 5000 resources that
still gave a `429` for one request in 300, so leave more room there.

The provider serves Prometheus metrics on port 8080. Checks that wait for
`--max-reconcile-rate` do not show in `workqueue_depth`, so compare the number of resources with what the flags allow.
This is above 1 when checks fall behind; replace 60 and 10 with your `--poll` in seconds and `--max-reconcile-rate`:

```promql
sum(crossplane_managed_resource_exists) / 60 / 10
```

A `workqueue_depth` that stays above 0, or `crossplane_managed_resource_synced` below `crossplane_managed_resource_exists`,
points to the server's limits or to other errors.
