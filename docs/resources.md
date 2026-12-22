# Resources

This page lists the managed resources, how Crossplane identifies them and what they can reference.

All resources are `v1alpha1` and namespaced. Every kind has an example in [`examples/`](../examples).

| Group | Kind | External name | References |
| --- | --- | --- | --- |
| `ipam.cloudipam.dev` | `Org` | UUID (server-assigned) | `hyperscalerRef` → Hyperscaler |
| | `Block` | UUID | `orgIdRef` → Org |
| | `Stage` | UUID | `blockIdRef` → Block, `stageTypeRef` → StageType |
| | `Subnetwork` | UUID | `stageIdRef` → Stage, `subnetTypeRef` → SubnetType |
| | `SecondaryRange` | UUID | `subnetworkIdRef` → Subnetwork |
| `catalog.cloudipam.dev` | `Hyperscaler` | slug = `metadata.name` | |
| | `StageType` | slug = `metadata.name` | |
| | `SubnetType` | slug = `metadata.name` | |
| `iam.cloudipam.dev` | `Role` | role name = `metadata.name` (id `roles/custom.<name>`) | |
| | `Group` | UUID | |
| | `ServiceAccount` | UUID | |
| | `ServiceAccountToken` | token id | `serviceAccountIdRef` → ServiceAccount |
| | `IdentityProvider` | provider id = `metadata.name` | |
| `admin.cloudipam.dev` | `Settings` | (single object per server) | |

`kubectl get cloudipam` lists all of them; `kubectl explain subnetwork.spec.forProvider` describes every field.
