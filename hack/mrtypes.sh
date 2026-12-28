#!/usr/bin/env bash
# Regenerates the CRD wrappers of all managed resources (run by go generate in apis/).
set -euo pipefail
cd "$(dirname "$0")/.."
gen=hack/mrtype.sh
cidr='// +kubebuilder:printcolumn:name="CIDR",type="string",JSONPath=".status.atProvider.cidr"'
used='// +kubebuilder:printcolumn:name="USED",type="string",JSONPath=".status.atProvider.capacity.utilization"'

d=apis/ipam/v1alpha1
REQ="name hyperscaler+" $gen $d Org "the top level of the address hierarchy: an organization that owns blocks."
REQ="orgId+ name cidr" $gen $d Block "an address block of an org." "$cidr" "$used"
REQ="blockId+ stageType+" $gen $d Stage "a stage, for example prod, carved out of a block." "$cidr" "$used"
REQ="stageId+ name subnetType+" $gen $d Subnetwork "a subnetwork allocated from a stage." "$cidr"
REQ="subnetworkId+ name kind cidr" $gen $d SecondaryRange "a secondary range of a subnetwork, for example for pods or services." "$cidr"

d=apis/catalog/v1alpha1
REQ="displayName" $gen $d Hyperscaler "a cloud provider that orgs allocate for. Its external name is the slug and defaults to metadata.name."
REQ="displayName" $gen $d StageType "a stage type, for example prod, that stages refer to. Its external name is the slug and defaults to metadata.name."
REQ="displayName" $gen $d SubnetType "a subnetwork type, for example internal, that subnetworks refer to. Its external name is the slug and defaults to metadata.name."

d=apis/iam/v1alpha1
REQ="title permissions" $gen $d Role "a custom IAM role built from single permissions. Its external name is the role name and defaults to metadata.name; the role id is roles/custom.<name>."
REQ="name" $gen $d Group "a group of users that roles can be granted to."
REQ="name" $gen $d ServiceAccount "a principal for automation that cannot sign in."
RULES="has(self.writeConnectionSecretToRef) => spec.writeConnectionSecretToRef is required: the server shows the token only once" \
  REQ="serviceAccountId+ name" $gen $d ServiceAccountToken "an API token of a service account. The secret is published to the connection Secret under the key token."
RULES="!(has(self.forProvider.kind) && self.forProvider.kind in ['okta', 'auth0', 'keycloak', 'oidc']) || has(self.forProvider.issuer) => spec.forProvider.issuer is required for okta, auth0, keycloak and oidc
!(has(self.forProvider.kind) && self.forProvider.kind == 'entra') || has(self.forProvider.tenantId) => spec.forProvider.tenantId is required for entra" \
  REQ="kind displayName clientId clientSecretEnv" $gen $d IdentityProvider "a sign-in provider, for example Google, Entra ID or Okta. Its external name is the provider id and defaults to metadata.name."
REQ="email" $gen $d User "a person who can sign in, found by e-mail address."
$gen $d IAMMember "one role granted to one member on one node of the hierarchy. All other grants stay as they are." \
  '// +kubebuilder:printcolumn:name="ROLE",type="string",JSONPath=".status.atProvider.role"'

$gen apis/admin/v1alpha1 Settings "the global settings of cloudipam, a single object per server. Deleting it leaves the server values as they are."
RULES="!(has(self.forProvider.kind) && self.forProvider.kind != 'email') || has(self.forProvider.urlEnv) => spec.forProvider.urlEnv is required for slack, teams and json
!(has(self.forProvider.kind) && self.forProvider.kind == 'json') || (has(self.forProvider.secretEnv) && self.forProvider.secretEnv != '') => spec.forProvider.secretEnv is required for json
!(has(self.forProvider.kind) && self.forProvider.kind == 'email') || has(self.forProvider.recipients) => spec.forProvider.recipients is required for email" \
  REQ="kind" $gen apis/admin/v1alpha1 Webhook "a target for alerts and changes: Slack, Teams, a signed JSON webhook or email. Its external name is the name of the target and defaults to metadata.name."
