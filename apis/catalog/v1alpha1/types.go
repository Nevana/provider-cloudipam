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

// Catalog entries are identified by their slug, which is the external name
// (crossplane.io/external-name). It defaults to metadata.name, so name the
// object after the slug, or set the annotation.

// Meta is what the server reports for every catalog entry.
type Meta struct {
	// Slug of the entry; equal to the external name.
	Slug string `json:"slug,omitempty"`
	// Revision of the entry, sent as If-Match on update and delete.
	Revision int64 `json:"revision,omitempty"`
	// CreatedAt is when the entry was created.
	CreatedAt string `json:"createdAt,omitempty"`
	// UpdatedAt is when the entry was last changed.
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// HyperscalerParameters are the configurable fields of a Hyperscaler.
type HyperscalerParameters struct {
	// DisplayName is a human-readable name.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	// +optional
	DisplayName *string `json:"displayName,omitempty"`

	// Description is free text.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Description *string `json:"description,omitempty"`

	// ReservedIPsPerSubnet is the number of addresses the cloud reserves in
	// every subnet (AWS 5, Azure 5, GCP 4). The server defaults to 0.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=256
	// +optional
	ReservedIPsPerSubnet *int64 `json:"reservedIpsPerSubnet,omitempty"`

	// Enabled is whether the hyperscaler can be selected for new orgs. The
	// server defaults to true.
	// +optional
	Enabled *bool `json:"enabled,omitempty"`
}

// HyperscalerObservation are the observable fields of a Hyperscaler.
type HyperscalerObservation struct {
	Meta `json:",inline"`

	DisplayName          string `json:"displayName,omitempty"`
	Description          string `json:"description,omitempty"`
	ReservedIPsPerSubnet int64  `json:"reservedIpsPerSubnet,omitempty"`
	Enabled              bool   `json:"enabled,omitempty"`
	// OrgCount is the number of orgs that use the hyperscaler.
	OrgCount int64 `json:"orgCount,omitempty"`
}

// CatalogEntryParameters are the configurable fields of a stage or subnet type.
type CatalogEntryParameters struct {
	// DisplayName is a human-readable name.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	// +optional
	DisplayName *string `json:"displayName,omitempty"`

	// Description is free text.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Description *string `json:"description,omitempty"`

	// SortOrder is the position in lists. The server defaults to 100.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=10000
	// +optional
	SortOrder *int64 `json:"sortOrder,omitempty"`

	// IsDefault marks the entry as pre-selected in forms.
	// +optional
	IsDefault *bool `json:"isDefault,omitempty"`
}

// CatalogEntryObservation are the observable fields of a stage or subnet type.
type CatalogEntryObservation struct {
	Meta `json:",inline"`

	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description,omitempty"`
	SortOrder   int64  `json:"sortOrder,omitempty"`
	IsDefault   bool   `json:"isDefault,omitempty"`
	// UsageCount is the number of stages or subnetworks of this type.
	UsageCount int64 `json:"usageCount,omitempty"`
}

// StageTypeParameters are the configurable fields of a StageType.
type StageTypeParameters struct {
	CatalogEntryParameters `json:",inline"`
}

// StageTypeObservation are the observable fields of a StageType.
type StageTypeObservation struct {
	CatalogEntryObservation `json:",inline"`
}

// SubnetTypeParameters are the configurable fields of a SubnetType.
type SubnetTypeParameters struct {
	CatalogEntryParameters `json:",inline"`
}

// SubnetTypeObservation are the observable fields of a SubnetType.
type SubnetTypeObservation struct {
	CatalogEntryObservation `json:",inline"`
}
