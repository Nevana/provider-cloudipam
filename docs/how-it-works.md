# How it works

This page explains how the provider allocates ranges, detects drift, and imports and deletes objects.

## References

`…Ref` fields name an object (or `…Selector` picks one by labels); the provider copies its external name into the field,
for example the org's UUID into `orgId`. The child waits until the parent is ready. Without `namespace` the object is in
the same namespace; with it, [in another one](configuration.md#separate-teams).

## Allocation

`Stage` and `Subnetwork` take `cidr` or `prefixLength`, not both. With `prefixLength` the server allocates the lowest
free range on create; it shows in `status.atProvider.cidr` and stays out of the spec. `prefixLength` cannot change
afterwards; `cidr` changes in place (the server refuses one that would orphan a child or overlap a sibling).

Blocks and stages show how full they are in `status.atProvider.capacity`, and in the column `USED` of `kubectl get`
(`0.25` is 25 %).

## Drift and late initialization

Every poll (`--poll`, default 1m) compares the fields you set with the server and patches the differences, guarded by
the object's revision (`If-Match`): a change made meanwhile by someone else is never overwritten blindly; the next
poll sees it. Fields you leave out are not managed; values the server chose are copied into the spec (late
initialization) so later changes on the server show as drift.

## Changes that cannot be applied

An object cannot move to another parent, and `prefixLength` only counts on create. When the spec asks for either, the
managed resource shows `Synced=False` and names the field; the object stays as it is. Undo the change, or delete the
managed resource and create it again.

## Existing objects

The provider does not take over an object that has the name you ask for. The managed resource shows `Synced=False` with
the id of the existing object. Set the annotation `crossplane.io/external-name` to that id to manage it. From then on
its fields follow the spec, and deleting the managed resource deletes it.

Catalog entries, roles, identity providers and webhooks are different: their external name is `metadata.name`, so an existing
entry with that name is managed right away. Use `managementPolicies: ["Observe"]` to only read it.

When a create was interrupted or its answer got lost, the provider looks the object up by name within its parent and
goes on with it. The annotation `cloudipam.dev/create-unconfirmed` marks such a create until the object is found. This
needs a name known in advance, so a `Stage` without `name` takes `metadata.name`.

## Objects deleted elsewhere

An object that was deleted on the server is created again. For tokens without super admin rights the server does not
say whether an object is missing or not allowed (`403`). The provider then checks its permission on the parent: with
it, the object is gone; without it, the error stays and nothing is created. A `403` on an `Org` can only be told apart
with a role on the root.

## Observe only

Set `spec.managementPolicies: ["Observe"]` and the external name to read an existing object without managing it
([example](../examples/ipam/observe-existing-org.yaml)). Other management policies (for example without `Delete`, to
orphan on delete) work as usual.

## Deletion

Deleting a managed resource deletes the object. `recursiveDelete: true` on orgs, blocks and stages also deletes their
children; without it the server refuses while children exist. `deletionProtection: true` makes the server refuse.
Deleting `Settings` leaves the server's settings as they are.

## Settings

Settings left out of `Settings` are not managed and keep the server's value; removing one from the spec does not reset
it. An empty text clears `alertmanagerUrl`, `elasticUrl`, `elasticApiKeyEnv`, `splunkHecUrl`, `splunkTokenEnv` and
`splunkIndex`, for example to switch off the export of the audit log. An empty `dashboardDefaultLayout` restores the
built-in dashboard. A setting that the server does not return is an error: the token needs super admin rights, or the
server is too old for it.

## Webhooks

A `Webhook` is one target for alerts and changes: Slack, Teams, a signed JSON webhook or email
([example](../examples/admin/webhook.yaml)). Targets without a managed resource stay as they are. It needs super admin
rights. Targets that the deployment of the server sets (`IPAM_MANAGED_SETTINGS`) can only be observed. The status shows in
`urlConfigured` and `secretConfigured` whether the server has the variables that the spec names.

## Secrets

A `ServiceAccountToken` writes the token and the server URL to the Secret named in `spec.writeConnectionSecretToRef`
(keys `token` and `url`). The token is never in the status. A token that expired, was revoked or is missing in the
Secret is replaced, and the Secret updated: rotate a token at once by deleting the Secret. A token whose secret is lost
is revoked.

With `renewBeforeDays` a token is replaced before it expires. The old one works until its own expiry, or until the
managed resource is deleted, so workloads have time to read the new one. This also keeps the token of a `ProviderConfig`
fresh: let its `credentials.secretRef` name the connection Secret, key `token`. The `ServiceAccountToken` itself needs
another config, because only super admins can make tokens for service accounts and a service account is never one. The
token of that config has to be renewed by hand.

Identity provider client secrets, webhook URLs and log export keys never pass through Kubernetes: those fields name environment
variables on the cloudipam server.

## Access

An `IAMMember` grants one role to one service account, group or user on one node, and leaves all other grants alone. A
grant removed elsewhere is made again; deleting the managed resource revokes it. It needs `ipam.iam.setPolicy` on the
node, which owners have. A `ServiceAccount`, its `ServiceAccountToken` and an `IAMMember` together give a workload access
to one part of the hierarchy ([service account and token](../examples/iam/serviceaccount.yaml),
[grant](../examples/iam/iammember.yaml)).

A new `User` of the provider `local` gets a mail with a link to set the password; this needs a mail server in
cloudipam. Users of other providers get no mail and sign in there.

## Compositions

[`examples/composition`](../examples/composition) offers teams a `SubnetAllocation` API built on `Subnetwork`.
