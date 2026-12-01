/*
Copyright 2026 The provider-cloud-ipam Authors.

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

// Everything in this group needs a super admin token.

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
	// +optional
	Members []string `json:"members,omitempty"`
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
// ServiceAccountToken. All of them are immutable: delete and recreate the
// object to rotate the token. A token that expired or was revoked is created
// again, and the connection Secret is updated.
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
// names an environment variable on the cloud-ipam server.
type IdentityProviderParameters struct {
	// Kind of provider.
	// +kubebuilder:validation:Enum=google;entra;oidc
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="kind is immutable"
	// +optional
	Kind *string `json:"kind,omitempty"`

	// DisplayName is shown on the sign-in page.
	// +kubebuilder:validation:MaxLength=128
	// +optional
	DisplayName *string `json:"displayName,omitempty"`

	// Issuer URL; required for oidc (https), fixed for the other kinds.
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
	AllowedDomains []string `json:"allowedDomains,omitempty"`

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
