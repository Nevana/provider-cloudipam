# Quickstart

This guide installs the provider, connects it to cloudipam and allocates a subnetwork.

## Prerequisites

- A Kubernetes cluster with [Crossplane v2](https://docs.crossplane.io/latest/get-started/install/).
- A running cloudipam 0.1.0-alpha.1 or newer that the cluster can reach.
- An API token, best of a service account (**Admin → Service accounts** in the web UI). To create an org, as this guide
  does, it needs `roles/ipam.owner` at the root.

## Install the provider

The current release is an alpha: anything may still change before 0.1.0.

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-cloudipam
spec:
  package: ghcr.io/nevana/provider-cloudipam:0.1.0-alpha.2
```

Wait until it is healthy:

```sh
kubectl wait provider.pkg/provider-cloudipam --for=condition=Healthy --timeout=3m
```

## Connect it to cloudipam

1. Store the token in a Secret:

   ```sh
   kubectl -n crossplane-system create secret generic cloudipam-token --from-literal=token=ipam_t_...
   ```

2. Apply a `ClusterProviderConfig` with the address of your server:

   ```yaml
   apiVersion: cloudipam.dev/v1alpha1
   kind: ClusterProviderConfig
   metadata:
     name: default
   spec:
     url: https://ipam.example.com
     credentials:
       source: Secret
       secretRef:
         namespace: crossplane-system
         name: cloudipam-token
         key: token
   ```

Every namespace of the cluster can use this config and its token. When several teams share the cluster, read
[Separate teams](configuration.md#separate-teams) first. [Configuration](configuration.md) also covers private CAs and
timeouts.

## Allocate a subnetwork

The files in [`examples/ipam`](../examples/ipam) create an org, a block, a stage and a subnetwork in the namespace
`team-a`. The stage and the subnetwork set `prefixLength`, so the server picks their ranges.

1. Apply them from a checkout of this repository:

   ```sh
   kubectl create namespace team-a
   kubectl apply -f examples/ipam/org.yaml -f examples/ipam/block.yaml \
     -f examples/ipam/stage.yaml -f examples/ipam/subnetwork.yaml
   ```

2. Wait for the subnetwork and read its range:

   ```sh
   kubectl -n team-a wait subnetwork.ipam.cloudipam.dev/acme-prod-app --for=condition=Ready --timeout=5m
   kubectl -n team-a get subnetwork.ipam.cloudipam.dev acme-prod-app -o jsonpath='{.status.atProvider.cidr}'
   ```

To clean up, run `kubectl -n team-a delete` on the objects, the subnetwork first. The example block has
`deletionProtection: true`; set it to `false` before you delete it.

## Verify a release

Release packages are signed with cosign (keyless, GitHub Actions OIDC):

```sh
cosign verify ghcr.io/nevana/provider-cloudipam:0.1.0-alpha.2 \
  --certificate-identity-regexp 'https://github.com/Nevana/provider-cloudipam/.github/workflows/release.yml@.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Releases after 0.1.0-alpha.2 also carry a build provenance, which names the commit and the workflow run, and an SBOM
in CycloneDX format. Check them with the [GitHub CLI](https://cli.github.com) and the version you installed:

```sh
version=<version>
gh attestation verify "oci://ghcr.io/nevana/provider-cloudipam:$version" --repo Nevana/provider-cloudipam

# The SBOM: every Go module in the provider
gh attestation verify "oci://ghcr.io/nevana/provider-cloudipam:$version" --repo Nevana/provider-cloudipam \
  --predicate-type https://cyclonedx.org/bom --format json --jq '.[0].verificationResult.statement.predicate'
```

## Build the package from source

You need Go and Docker. Replace `registry.example.com/provider-cloudipam` with a repository your cluster can pull from:

```sh
git clone https://github.com/Nevana/provider-cloudipam.git
cd provider-cloudipam
make xpkg VERSION=0.1.0-dev
.work/bin/crossplane xpkg push -f _output/provider-cloudipam-0.1.0-dev.xpkg \
  registry.example.com/provider-cloudipam:0.1.0-dev
```

Add `PLATFORM=linux/arm64` to `make xpkg` for ARM nodes. To try the provider without a package, `make run` installs the
CRDs and runs it on your machine against the current `kubectl` context.

## Next steps

- [Resources](resources.md): every kind, with its references
- [How it works](how-it-works.md): allocation, drift, import and deletion
- [`examples/composition`](../examples/composition): offer teams a self-service subnet API
