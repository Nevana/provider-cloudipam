# How it works

This page explains how the provider allocates ranges, detects drift, and imports and deletes objects.

## References

`…Ref` fields name an object in the same namespace (or `…Selector` picks one by labels); the provider copies its
external name into the field, for example the org's UUID into `orgId`. The child waits until the parent is ready.

## Allocation

`Stage` and `Subnetwork` take `cidr` or `prefixLength`, not both. With `prefixLength` the server allocates the lowest
free range on create; it shows in `status.atProvider.cidr` and stays out of the spec. `prefixLength` cannot change
afterwards; `cidr` changes in place (the server refuses one that would orphan a child or overlap a sibling).

## Drift and late initialization

Every poll (`--poll`, default 1m) compares the fields you set with the server and patches the differences, guarded by
the object's revision (`If-Match`): a change made meanwhile by someone else is never overwritten blindly; the next
poll sees it. Fields you leave out are not managed; values the server chose are copied into the spec (late
initialization) so later changes on the server show as drift.

## Finding objects again

The hierarchy, groups and service accounts are looked up by name within their parent when the external name is
missing, so a create that was interrupted before the UUID was saved is picked up instead of failing with "name taken".
Several matches are an error, never a guess.

## Observe only

Set `spec.managementPolicies: ["Observe"]` and the external name to read an existing object without managing it
([example](../examples/ipam/observe-existing-org.yaml)). Other management policies (for example without `Delete`, to
orphan on delete) work as usual.

## Deletion

Deleting a managed resource deletes the object. `recursiveDelete: true` on orgs, blocks and stages also deletes their
children; without it the server refuses while children exist. `deletionProtection: true` makes the server refuse.
Deleting `Settings` leaves the server's settings as they are.

## Secrets

A `ServiceAccountToken` writes the token and the server URL to the Secret named in `spec.writeConnectionSecretToRef`
(keys `token` and `url`). The token is never in the status. A token that expired or was revoked is created again and
the Secret updated: rotate a token by deleting the managed resource. Identity provider client secrets and log export
keys never pass through Kubernetes: those fields name environment variables on the cloudipam server.

## Compositions

[`examples/composition`](../examples/composition) offers teams a `SubnetAllocation` API built on `Subnetwork`.
