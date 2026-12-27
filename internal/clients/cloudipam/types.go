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

package cloudipam

// Wire types of the objects the provider manages, as the server returns them.

// Meta is common to the objects with a revision.
type Meta struct {
	Revision  int64  `json:"revision"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Capacity counts the addresses of a block or stage. The counts are decimal
// strings (IPv6-safe).
type Capacity struct {
	Total             string  `json:"total"`
	Allocated         string  `json:"allocated"`
	Available         string  `json:"available"`
	Utilization       float64 `json:"utilization"`
	LargestFreePrefix *int64  `json:"largest_free_prefix"`
}

// Org is /v1/orgs/{id}.
type Org struct {
	Meta
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	DisplayName        string            `json:"display_name"`
	Description        string            `json:"description"`
	Hyperscaler        string            `json:"hyperscaler"`
	Labels             map[string]string `json:"labels"`
	DeletionProtection bool              `json:"deletion_protection"`
	BlockCount         int64             `json:"block_count"`
}

// Block is /v1/blocks/{id}.
type Block struct {
	Meta
	ID                 string            `json:"id"`
	OrgID              string            `json:"org_id"`
	Name               string            `json:"name"`
	CIDR               string            `json:"cidr"`
	Description        string            `json:"description"`
	Labels             map[string]string `json:"labels"`
	DeletionProtection bool              `json:"deletion_protection"`
	Capacity           *Capacity         `json:"capacity"`
}

// Stage is /v1/stages/{id}.
type Stage struct {
	Meta
	ID                 string            `json:"id"`
	BlockID            string            `json:"block_id"`
	Name               string            `json:"name"`
	StageType          string            `json:"stage_type"`
	CIDR               string            `json:"cidr"`
	Description        string            `json:"description"`
	Labels             map[string]string `json:"labels"`
	DeletionProtection bool              `json:"deletion_protection"`
	Capacity           *Capacity         `json:"capacity"`
}

// Subnetwork is /v1/subnetworks/{id}.
type Subnetwork struct {
	Meta
	ID                  string            `json:"id"`
	StageID             string            `json:"stage_id"`
	Name                string            `json:"name"`
	SubnetType          string            `json:"subnet_type"`
	CIDR                string            `json:"cidr"`
	Region              *string           `json:"region"`
	CloudRef            *string           `json:"cloud_ref"`
	Description         string            `json:"description"`
	Labels              map[string]string `json:"labels"`
	TotalAddresses      string            `json:"total_addresses"`
	UsableAddresses     string            `json:"usable_addresses"`
	SecondaryRangeCount int64             `json:"secondary_range_count"`
}

// SecondaryRange is /v1/secondary-ranges/{id}.
type SecondaryRange struct {
	Meta
	ID             string            `json:"id"`
	SubnetworkID   string            `json:"subnetwork_id"`
	Name           string            `json:"name"`
	Kind           string            `json:"kind"`
	CIDR           string            `json:"cidr"`
	Description    string            `json:"description"`
	Labels         map[string]string `json:"labels"`
	TotalAddresses string            `json:"total_addresses"`
}

// Hyperscaler is /v1/hyperscalers/{slug}.
type Hyperscaler struct {
	Meta
	Slug                 string `json:"slug"`
	DisplayName          string `json:"display_name"`
	Description          string `json:"description"`
	ReservedIPsPerSubnet int64  `json:"reserved_ips_per_subnet"`
	Enabled              bool   `json:"enabled"`
	OrgCount             int64  `json:"org_count"`
}

// CatalogEntry is /v1/stage-types/{slug} and /v1/subnet-types/{slug}.
type CatalogEntry struct {
	Meta
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
	SortOrder   int64  `json:"sort_order"`
	IsDefault   bool   `json:"is_default"`
	UsageCount  int64  `json:"usage_count"`
}

// Role is /v1/iam/roles/{id}.
type Role struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
	Builtin     bool     `json:"builtin"`
}

// GroupMember is one member of a group.
type GroupMember struct {
	UserID string `json:"user_id"`
	Source string `json:"source"`
}

// Group is /v1/iam/groups/{id}.
type Group struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	DisplayName string         `json:"display_name"`
	Description string         `json:"description"`
	Members     []GroupMember  `json:"members"`
	Mappings    []GroupMapping `json:"mappings"`
}

// GroupMapping adds the members of a group of an identity provider.
type GroupMapping struct {
	Provider      string `json:"provider"`
	ExternalGroup string `json:"external_group"`
}

// ManualMembers returns the user IDs added by hand (not synced from an identity provider).
func (g *Group) ManualMembers() []string {
	out := []string{}
	for _, m := range g.Members {
		if m.Source == "manual" {
			out = append(out, m.UserID)
		}
	}
	return out
}

// ServiceAccount is /v1/iam/service-accounts/{id}.
type ServiceAccount struct {
	Meta
	ID       string `json:"id"`
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
	Managed  bool   `json:"managed"`
}

// Token is an API token of a service account. Secret is set only in the
// answer to the create request.
type Token struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
	Secret    string `json:"token,omitempty"`
}

// IdentityProvider is /v1/iam/identity-providers/{id}.
type IdentityProvider struct {
	Meta
	ID               string   `json:"id"`
	Kind             string   `json:"kind"`
	DisplayName      string   `json:"display_name"`
	Issuer           string   `json:"issuer"`
	ClientID         string   `json:"client_id"`
	ClientSecretEnv  string   `json:"client_secret_env"`
	TenantID         string   `json:"tenant_id"`
	AllowedDomains   []string `json:"allowed_domains"`
	GroupsClaim      string   `json:"groups_claim"`
	AutoProvision    bool     `json:"auto_provision"`
	Enabled          bool     `json:"enabled"`
	SecretConfigured bool     `json:"secret_configured"`
	RedirectURI      string   `json:"redirect_uri"`
}

// Identified is an object with an id assigned by the server.
type Identified interface{ ExternalID() string }

// ExternalID returns the id of the org.
func (o *Org) ExternalID() string { return o.ID }

// ExternalID returns the id of the block.
func (o *Block) ExternalID() string { return o.ID }

// ExternalID returns the id of the stage.
func (o *Stage) ExternalID() string { return o.ID }

// ExternalID returns the id of the subnetwork.
func (o *Subnetwork) ExternalID() string { return o.ID }

// ExternalID returns the id of the secondary range.
func (o *SecondaryRange) ExternalID() string { return o.ID }

// ExternalID returns the id of the group.
func (g *Group) ExternalID() string { return g.ID }

// ExternalID returns the id of the service account.
func (a *ServiceAccount) ExternalID() string { return a.ID }

// User is /v1/iam/users/{id}.
type User struct {
	Meta
	ID          string `json:"id"`
	Email       string `json:"email"`
	Provider    string `json:"provider"`
	DisplayName string `json:"display_name"`
	Disabled    bool   `json:"disabled"`
	SuperAdmin  bool   `json:"is_super_admin"`
}

// ExternalID is the external name.
func (u *User) ExternalID() string { return u.ID }

// Policy is /v1/iam/policy: the bindings made on one node.
type Policy struct {
	Etag     string    `json:"etag"`
	Bindings []Binding `json:"bindings"`
}

// Binding grants a role to members.
type Binding struct {
	Role    string   `json:"role"`
	Members []Member `json:"members"`
}

// Member is a user, a group or a serviceAccount.
type Member struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}
