# Coming from the OpenTofu provider

The [OpenTofu provider](https://github.com/Nevana/terraform-provider-cloudipam) and this provider cover the same objects.
This page maps the terms.

| OpenTofu | Crossplane |
| --- | --- |
| `cloudipam_<type>` resource | The matching kind in [Resources](resources.md), fields in camelCase under `spec.forProvider` |
| Provider block | `ClusterProviderConfig` / `ProviderConfig` |
| Data sources (`cloudipam_org`, …) | The same kind with `managementPolicies: ["Observe"]` |
| `tofu import` | Set the `crossplane.io/external-name` annotation |
| `cloudipam_next_available`, `cloudipam_lookup` | Not offered: allocate with `prefixLength`, look up in the cloudipam UI or API |
| `timeouts` block | Not needed: reconciles are short and retried |
| `token` attribute of `cloudipam_service_account_token` (in the state) | Connection Secret |
| Unsetting `description` clears it | Unset means "not managed"; set `""` to clear |
