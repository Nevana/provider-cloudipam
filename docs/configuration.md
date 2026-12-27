# Configuration

This page describes how the provider connects to cloudipam: the server, the token, TLS and access per namespace.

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
