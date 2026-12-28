<!-- markdownlint-disable MD013 MD033 MD041 -->
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/hero-dark.png">
    <img src="assets/hero-light.png" width="400" alt="An AWS block managed by cloudipam. In the stage dev the new subnetwork checkout got the free range 10.20.10.0/24.">
  </picture>
</p>

<h1 align="center">provider-cloudipam</h1>

<p align="center">
  Allocate IP ranges as Kubernetes resources, with Crossplane and cloudipam.
</p>

<p align="center">
  <a href="https://github.com/Nevana/provider-cloudipam/actions/workflows/ci.yml"><img src="https://github.com/Nevana/provider-cloudipam/actions/workflows/ci.yml/badge.svg" alt="CI status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache 2.0"></a>
</p>

<p align="center">
  <a href="https://cloudipam.dev">Website</a> ·
  <a href="https://demo.cloudipam.dev">Live demo</a> ·
  <a href="docs/quickstart.md">Quickstart</a> ·
  <a href="docs/README.md">Documentation</a> ·
  <a href="examples">Examples</a> ·
  <a href="https://github.com/Nevana/cloudipam">cloudipam</a> ·
  <a href="https://github.com/Nevana/provider-cloudipam/issues/new/choose">Issues</a>
</p>
<!-- markdownlint-enable MD013 MD033 MD041 -->

`provider-cloudipam` is a [Crossplane](https://crossplane.io) provider for
[cloudipam](https://github.com/Nevana/cloudipam), a self-hosted IP address manager. It has these managed resources:

- **Address hierarchy:** `Org`, `Block`, `Stage`, `Subnetwork`, `SecondaryRange`
- **Catalogs:** `Hyperscaler`, `StageType`, `SubnetType`
- **Access:** `Role`, `IAMMember`, `User`, `Group`, `ServiceAccount`, `ServiceAccountToken`, `IdentityProvider`
- **Server:** `Settings`, `Webhook`

Give a `Subnetwork` a prefix length and the server picks a free range:

```yaml
apiVersion: ipam.cloudipam.dev/v1alpha1
kind: Subnetwork
metadata:
  name: checkout
  namespace: team-a
spec:
  forProvider:
    stageIdRef:
      name: prod          # a Stage, here in the same namespace
    name: checkout
    subnetType: internal
    prefixLength: 24      # the range shows in status.atProvider.cidr
```

## Install

> [!NOTE]
> The current release, `0.1.0-alpha.3`, is an alpha: anything may still change before 0.1.0.

The provider needs Crossplane v2. Install it with the Crossplane CLI:

```sh
crossplane xpkg install provider ghcr.io/nevana/provider-cloudipam:0.1.0-alpha.3
```

Or declare it:

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-cloudipam
spec:
  package: ghcr.io/nevana/provider-cloudipam:0.1.0-alpha.3
```

## Configure

Store an API token in a Secret and point a `ClusterProviderConfig` at your server:

```sh
kubectl -n crossplane-system create secret generic cloudipam-token --from-literal=token=ipam_t_...
```

```yaml
apiVersion: cloudipam.dev/v1alpha1
kind: ClusterProviderConfig
metadata:
  name: default           # used by every managed resource without spec.providerConfigRef
spec:
  url: https://ipam.example.com
  credentials:
    source: Secret
    secretRef:
      namespace: crossplane-system
      name: cloudipam-token
      key: token
```

A namespaced `ProviderConfig` gives one team its own token. The [quickstart](docs/quickstart.md) goes on from here to a
first allocation.

## Documentation

| Page | What you find |
| --- | --- |
| [Quickstart](docs/quickstart.md) | Install the provider, connect it and allocate a subnetwork |
| [Configuration](docs/configuration.md) | Server, token, TLS, access per namespace, provider flags |
| [Resources](docs/resources.md) | Every kind, its external name and its references |
| [How it works](docs/how-it-works.md) | Allocation, drift, import, deletion and Secrets |
| [Coming from the OpenTofu provider](docs/coming-from-opentofu.md) | Which term maps to which |
| [Examples](examples) | A manifest for every kind, and a composition for self-service subnets |

## Developing

You need Go; `make` downloads the version in [`go.mod`](go.mod). `make image` and `make xpkg` also need Docker.

```sh
make generate   # after changing apis/
make test       # unit tests, and CRD validation against a real API server
make run        # run the provider against the current kubectl context
make xpkg       # build the Crossplane package
```

[CONTRIBUTING.md](CONTRIBUTING.md) has the details.

## Feedback

Found a bug, missing a feature or stuck?
[Open an issue](https://github.com/Nevana/provider-cloudipam/issues/new/choose). The project does not take pull requests
from outside; [CONTRIBUTING.md](CONTRIBUTING.md) explains how you can help. Please report vulnerabilities privately, as
described in [SECURITY.md](SECURITY.md). Changes per version are in the [changelog](CHANGELOG.md).

## License

[Apache License 2.0](LICENSE)
