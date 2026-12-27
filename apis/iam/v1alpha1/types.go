/*
Copyright 2026 The provider-cloudipam Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

// Everything in this group needs a super admin token, except IAMMember.

// ── Role ───────────────────────────────────────────────────────────────────

// RoleParameters are the configurable fields of a Role. The role name is the
// external name, which defaults to metadata.name.
type RoleParameters struct {
	// Title shown in the UI.
	// +kubebuilder:validation:MaxLength=128
	// +optional
	Title *string `json:"title,omitempty"`

	// Description of the role.
	// +kubebuilder:validation:MaxLength=512
	// +optional
	Description *string `json:"description,omitempty"`

	// Permissions such as ipam.subnetworks.create; GET /v1/iam/permissions
	// lists the valid ones.
	// +listType=set
	// +kubebuilder:validation:MinItems=1
	// +optional
	Permissions []string `json:"permissions,omitempty"`
}

// RoleObservation are the observable fields of a Role.
type RoleObservation struct {
	// ID of the role, roles/custom.<name>; use it in IAM bindings.
	ID          string   `json:"id,omitempty"`
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

// ── Group ──────────────────────────────────────────────────────────────────

// GroupParameters are the configurable fields of a Group.
type GroupParameters struct {
	// Name of the group, a slug unique on the server.
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`
	// +optional
	Name *string `json:"name,omitempty"`

	// DisplayName is a human-readable name.
	// +kubebuilder:validation:MaxLength=128
	// +optional
	DisplayName *string `json:"displayName,omitempty"`

	// Description is free text.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Description *string `json:"description,omitempty"`

	// Members are the user IDs of the manually added members. Leave unset to
	// not manage members; set to [] to remove all. Members synced from an
	// identity provider are kept and not listed.
	// +listType=set
	// +crossplane:generate:reference:type=User
	// +crossplane:generate:reference:refFieldName=MemberRefs
	// +crossplane:generate:reference:selectorFieldName=MemberSelector
	// +optional
	Members []string `json:"members,omitzero"`

	// MemberRefs reference Users to set members.
	// +optional
	MemberRefs []xpv2.NamespacedReference `json:"memberRefs,omitempty"`

	// MemberSelector selects Users to set members.
	// +optional
	MemberSelector *xpv2.NamespacedSelector `json:"memberSelector,omitempty"`

	// Mappings add the members of groups of an identity provider when they
	// sign in. Leave unset to not manage mappings; set to [] to remove all.
	// +optional
	Mappings []GroupMapping `json:"mappings,omitzero"`
}

// GroupMapping maps a group of an identity provider to a cloudipam group.
type GroupMapping struct {
	// Provider is the id of the identity provider.
	// +crossplane:generate:reference:type=IdentityProvider
	// +optional
	Provider *string `json:"provider,omitempty"`

	// ProviderRef references an IdentityProvider to set provider.
	// +optional
	ProviderRef *xpv2.NamespacedReference `json:"providerRef,omitempty"`

	// ProviderSelector selects an IdentityProvider to set provider.
	// +optional
	ProviderSelector *xpv2.NamespacedSelector `json:"providerSelector,omitempty"`

	// ExternalGroup is the group at the identity provider as the groups claim
	// names it, for example a Google group address or an Entra group object id.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	ExternalGroup string `json:"externalGroup"`
}

// GroupObservation are the observable fields of a Group.
type GroupObservation struct {
	// ID of the group (a UUID); also the external name.
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description,omitempty"`
	// Members are the manually added members.
	Members []string `json:"members,omitempty"`
	// Mappings from groups of identity providers, as provider/group.
	Mappings []string `json:"mappings,omitempty"`
}

// ── ServiceAccount ─────────────────────────────────────────────────────────

// ServiceAccountParameters are the configurable fields of a ServiceAccount.
type ServiceAccountParameters struct {
	// Name of the service account, starting with sa-.
	// +kubebuilder:validation:Pattern=`^sa-[a-z0-9]([a-z0-9-]{0,56}[a-z0-9])?$`
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="name is immutable"
	// +optional
	Name *string `json:"name,omitempty"`

	// Disabled revokes all tokens of the service account at once.
	// +optional
	Disabled *bool `json:"disabled,omitempty"`
}

// ServiceAccountObservation are the observable fields of a ServiceAccount.
type ServiceAccountObservation struct {
	// ID of the service account (a UUID); also the external name.
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	// Managed is true when the deployment declares the service account
	// (IPAM_MANAGED_IAM); the server then refuses changes.
	Managed  bool  `json:"managed,omitempty"`
	Revision int64 `json:"revision,omitempty"`
}

// ── ServiceAccountToken ────────────────────────────────────────────────────

// ServiceAccountTokenParameters are the configurable fields of a
// ServiceAccountToken. All of them but renewBeforeDays are immutable: delete
// and recreate the object to rotate the token. A token that expired, was
// revoked or is missing in the connection Secret is replaced.
// +kubebuilder:validation:XValidation:rule="!has(self.renewBeforeDays) || self.renewBeforeDays < (has(self.expiresInDays) ? self.expiresInDays : 90)",message="renewBeforeDays must be smaller than expiresInDays (90 when not set)"
type ServiceAccountTokenParameters struct {
	// ServiceAccountID is the ID of the service account that owns the token.
	// +crossplane:generate:reference:type=ServiceAccount
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="serviceAccountId is immutable"
	// +optional
	ServiceAccountID *string `json:"serviceAccountId,omitempty"`

	// ServiceAccountIDRef references a ServiceAccount to set serviceAccountId.
	// +optional
	ServiceAccountIDRef *xpv2.NamespacedReference `json:"serviceAccountIdRef,omitempty"`

	// ServiceAccountIDSelector selects a ServiceAccount to set serviceAccountId.
	// +optional
	ServiceAccountIDSelector *xpv2.NamespacedSelector `json:"serviceAccountIdSelector,omitempty"`

	// Name of the token.
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="name is immutable"
	// +optional
	Name *string `json:"name,omitempty"`

	// ExpiresInDays is the lifetime in days. The server defaults to 90.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=365
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="expiresInDays is immutable"
	// +optional
	ExpiresInDays *int64 `json:"expiresInDays,omitempty"`

	// RenewBeforeDays replaces the token when fewer days than this are left.
	// The old one works until it expires, so workloads have time to read the
	// new one. Without it a token is replaced only after it has expired.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=364
	// +optional
	RenewBeforeDays *int64 `json:"renewBeforeDays,omitempty"`
}

// ServiceAccountTokenObservation are the observable fields of a
// ServiceAccountToken. The secret is never in the status: it is written to
// the connection Secret (spec.writeConnectionSecretToRef) under "token".
type ServiceAccountTokenObservation struct {
	// ID of the token; also the external name.
	ID               string `json:"id,omitempty"`
	ServiceAccountID string `json:"serviceAccountId,omitempty"`
	Name             string `json:"name,omitempty"`
	// ExpiresAt is when the token expires.
	ExpiresAt string `json:"expiresAt,omitempty"`
}

// ── IdentityProvider ───────────────────────────────────────────────────────

// IdentityProviderParameters are the configurable fields of an
// IdentityProvider. The provider id (a slug) is the external name, which
// defaults to metadata.name. The client secret is never sent: clientSecretEnv
// names an environment variable on the cloudipam server.
type IdentityProviderParameters struct {
	// Kind of provider. The server allows one provider of each kind.
	// +kubebuilder:validation:Enum=google;entra;okta;auth0;keycloak;gitlab;oidc
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="kind is immutable"
	// +optional
	Kind *string `json:"kind,omitempty"`

	// DisplayName is shown on the sign-in page.
	// +kubebuilder:validation:MaxLength=128
	// +optional
	DisplayName *string `json:"displayName,omitempty"`

	// Issuer URL (https); required for okta, auth0, keycloak and oidc. gitlab
	// defaults to https://gitlab.com.
	// +optional
	Issuer *string `json:"issuer,omitempty"`

	// ClientID is the OAuth client id.
	// +optional
	ClientID *string `json:"clientId,omitempty"`

	// ClientSecretEnv is the name of the server environment variable that
	// holds the client secret, for example IPAM_OIDC_GOOGLE_SECRET.
	// +optional
	ClientSecretEnv *string `json:"clientSecretEnv,omitempty"`

	// TenantID is required for entra.
	// +optional
	TenantID *string `json:"tenantId,omitempty"`

	// AllowedDomains are the e-mail domains that may sign in; empty allows all.
	// +listType=set
	// +optional
	AllowedDomains []string `json:"allowedDomains,omitzero"`

	// GroupsClaim is the token claim that lists the user's groups. The server
	// defaults to groups.
	// +optional
	GroupsClaim *string `json:"groupsClaim,omitempty"`

	// AutoProvision creates users on their first sign-in. Defaults to true.
	// +optional
	AutoProvision *bool `json:"autoProvision,omitempty"`

	// Enabled is whether users can sign in with this provider. Defaults to true.
	// +optional
	Enabled *bool `json:"enabled,omitempty"`
}

// IdentityProviderObservation are the observable fields of an IdentityProvider.
type IdentityProviderObservation struct {
	ID              string   `json:"id,omitempty"`
	Kind            string   `json:"kind,omitempty"`
	DisplayName     string   `json:"displayName,omitempty"`
	Issuer          string   `json:"issuer,omitempty"`
	ClientID        string   `json:"clientId,omitempty"`
	ClientSecretEnv string   `json:"clientSecretEnv,omitempty"`
	TenantID        string   `json:"tenantId,omitempty"`
	AllowedDomains  []string `json:"allowedDomains,omitempty"`
	GroupsClaim     string   `json:"groupsClaim,omitempty"`
	AutoProvision   bool     `json:"autoProvision,omitempty"`
	Enabled         bool     `json:"enabled,omitempty"`
	// SecretConfigured is whether the secret variable is set on the server.
	SecretConfigured bool `json:"secretConfigured,omitempty"`
	// RedirectURI must be registered at the identity provider.
	RedirectURI string `json:"redirectUri,omitempty"`
	Revision    int64  `json:"revision,omitempty"`
}

// ── User ───────────────────────────────────────────────────────────────────

// UserParameters are the configurable fields of a User.
type UserParameters struct {
	// Email is the address the user signs in with.
	// +kubebuilder:validation:Pattern=`^[^@\s]+@[^@\s]+\.[^@\s]+$`
	// +optional
	Email *string `json:"email,omitempty"`

	// Provider is the id of the identity provider the user signs in with. The
	// default local means a password: creating a local user mails an invitation
	// with a link to set it, which needs a mail server in cloudipam. No mail is
	// sent for other providers or for users that exist.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="provider is immutable"
	// +optional
	Provider *string `json:"provider,omitempty"`

	// DisplayName is a human-readable name.
	// +kubebuilder:validation:MaxLength=128
	// +optional
	DisplayName *string `json:"displayName,omitempty"`

	// Disabled users cannot sign in.
	// +optional
	Disabled *bool `json:"disabled,omitempty"`
}

// UserObservation are the observable fields of a User.
type UserObservation struct {
	// ID of the user (a UUID); also the external name.
	ID          string `json:"id,omitempty"`
	Email       string `json:"email,omitempty"`
	Provider    string `json:"provider,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
	SuperAdmin  bool   `json:"superAdmin,omitempty"`
	Revision    int64  `json:"revision,omitempty"`
}

// ── IAMMember ──────────────────────────────────────────────────────────────

// IAMMemberParameters are the configurable fields of an IAMMember: one node,
// one role and one member. All of them are immutable.
// +kubebuilder:validation:XValidation:rule="[has(self.root), has(self.orgId) || has(self.orgIdRef) || has(self.orgIdSelector), has(self.blockId) || has(self.blockIdRef) || has(self.blockIdSelector), has(self.stageId) || has(self.stageIdRef) || has(self.stageIdSelector), has(self.subnetworkId) || has(self.subnetworkIdRef) || has(self.subnetworkIdSelector)].filter(x, x).size() == 1",message="set exactly one of root, orgId, blockId, stageId and subnetworkId (or its Ref or Selector)"
// +kubebuilder:validation:XValidation:rule="[has(self.serviceAccountId) || has(self.serviceAccountIdRef) || has(self.serviceAccountIdSelector), has(self.groupId) || has(self.groupIdRef) || has(self.groupIdSelector), has(self.userId) || has(self.userIdRef) || has(self.userIdSelector)].filter(x, x).size() == 1",message="set exactly one of serviceAccountId, groupId and userId (or its Ref or Selector)"
// +kubebuilder:validation:XValidation:rule="has(self.role) || has(self.roleRef) || has(self.roleSelector)",message="role is a required parameter"
type IAMMemberParameters struct {
	// Root grants the role on everything.
	// +kubebuilder:validation:XValidation:rule="self",message="root is true or not set"
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="root is immutable"
	// +optional
	Root *bool `json:"root,omitempty"`

	// OrgID is the org to grant the role on.
	// +crossplane:generate:reference:type=github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1.Org
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="orgId is immutable"
	// +optional
	OrgID *string `json:"orgId,omitempty"`

	// OrgIDRef references an Org to set orgId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="orgIdRef is immutable"
	// +optional
	OrgIDRef *xpv2.NamespacedReference `json:"orgIdRef,omitempty"`

	// OrgIDSelector selects an Org to set orgId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="orgIdSelector is immutable"
	// +optional
	OrgIDSelector *xpv2.NamespacedSelector `json:"orgIdSelector,omitempty"`

	// BlockID is the block to grant the role on.
	// +crossplane:generate:reference:type=github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1.Block
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="blockId is immutable"
	// +optional
	BlockID *string `json:"blockId,omitempty"`

	// BlockIDRef references a Block to set blockId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="blockIdRef is immutable"
	// +optional
	BlockIDRef *xpv2.NamespacedReference `json:"blockIdRef,omitempty"`

	// BlockIDSelector selects a Block to set blockId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="blockIdSelector is immutable"
	// +optional
	BlockIDSelector *xpv2.NamespacedSelector `json:"blockIdSelector,omitempty"`

	// StageID is the stage to grant the role on.
	// +crossplane:generate:reference:type=github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1.Stage
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="stageId is immutable"
	// +optional
	StageID *string `json:"stageId,omitempty"`

	// StageIDRef references a Stage to set stageId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="stageIdRef is immutable"
	// +optional
	StageIDRef *xpv2.NamespacedReference `json:"stageIdRef,omitempty"`

	// StageIDSelector selects a Stage to set stageId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="stageIdSelector is immutable"
	// +optional
	StageIDSelector *xpv2.NamespacedSelector `json:"stageIdSelector,omitempty"`

	// SubnetworkID is the subnetwork to grant the role on.
	// +crossplane:generate:reference:type=github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1.Subnetwork
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="subnetworkId is immutable"
	// +optional
	SubnetworkID *string `json:"subnetworkId,omitempty"`

	// SubnetworkIDRef references a Subnetwork to set subnetworkId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="subnetworkIdRef is immutable"
	// +optional
	SubnetworkIDRef *xpv2.NamespacedReference `json:"subnetworkIdRef,omitempty"`

	// SubnetworkIDSelector selects a Subnetwork to set subnetworkId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="subnetworkIdSelector is immutable"
	// +optional
	SubnetworkIDSelector *xpv2.NamespacedSelector `json:"subnetworkIdSelector,omitempty"`

	// Role is the id of the role, for example roles/ipam.allocator.
	// +crossplane:generate:reference:type=Role
	// +crossplane:generate:reference:extractor=RoleID()
	// +kubebuilder:validation:Pattern=`^roles/.+`
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="role is immutable"
	// +optional
	Role *string `json:"role,omitempty"`

	// RoleRef references a Role to set role.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="roleRef is immutable"
	// +optional
	RoleRef *xpv2.NamespacedReference `json:"roleRef,omitempty"`

	// RoleSelector selects a Role to set role.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="roleSelector is immutable"
	// +optional
	RoleSelector *xpv2.NamespacedSelector `json:"roleSelector,omitempty"`

	// ServiceAccountID is the service account that gets the role.
	// +crossplane:generate:reference:type=ServiceAccount
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="serviceAccountId is immutable"
	// +optional
	ServiceAccountID *string `json:"serviceAccountId,omitempty"`

	// ServiceAccountIDRef references a ServiceAccount to set serviceAccountId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="serviceAccountIdRef is immutable"
	// +optional
	ServiceAccountIDRef *xpv2.NamespacedReference `json:"serviceAccountIdRef,omitempty"`

	// ServiceAccountIDSelector selects a ServiceAccount to set serviceAccountId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="serviceAccountIdSelector is immutable"
	// +optional
	ServiceAccountIDSelector *xpv2.NamespacedSelector `json:"serviceAccountIdSelector,omitempty"`

	// GroupID is the group that gets the role.
	// +crossplane:generate:reference:type=Group
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="groupId is immutable"
	// +optional
	GroupID *string `json:"groupId,omitempty"`

	// GroupIDRef references a Group to set groupId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="groupIdRef is immutable"
	// +optional
	GroupIDRef *xpv2.NamespacedReference `json:"groupIdRef,omitempty"`

	// GroupIDSelector selects a Group to set groupId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="groupIdSelector is immutable"
	// +optional
	GroupIDSelector *xpv2.NamespacedSelector `json:"groupIdSelector,omitempty"`

	// UserID is the user that gets the role.
	// +crossplane:generate:reference:type=User
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="userId is immutable"
	// +optional
	UserID *string `json:"userId,omitempty"`

	// UserIDRef references a User to set userId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="userIdRef is immutable"
	// +optional
	UserIDRef *xpv2.NamespacedReference `json:"userIdRef,omitempty"`

	// UserIDSelector selects a User to set userId.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="userIdSelector is immutable"
	// +optional
	UserIDSelector *xpv2.NamespacedSelector `json:"userIdSelector,omitempty"`
}

// IAMMemberObservation are the observable fields of an IAMMember.
type IAMMemberObservation struct {
	// Node is the kind and id of the node, for example stage/<id>.
	Node string `json:"node,omitempty"`
	// Parent is the node above it. With permission on the parent, a node that
	// cannot be read is known to be deleted.
	Parent string `json:"parent,omitempty"`
	Role   string `json:"role,omitempty"`
	// Member is the type and id of the member, for example group/<id>.
	Member string `json:"member,omitempty"`
}
