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

// Meta is what the server reports for every object of the hierarchy.
type Meta struct {
	// ID assigned by the server (a UUID); also the external name.
	ID string `json:"id,omitempty"`
	// Revision of the object, sent as If-Match on update and delete.
	Revision int64 `json:"revision,omitempty"`
	// CreatedAt is when the object was created.
	CreatedAt string `json:"createdAt,omitempty"`
	// UpdatedAt is when the object was last changed.
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// Capacity counts the addresses of a block or stage.
type Capacity struct {
	// Total addresses, as a decimal string (IPv6-safe).
	Total string `json:"total,omitempty"`
	// Allocated addresses: held by the direct children.
	Allocated string `json:"allocated,omitempty"`
	// Available addresses.
	Available string `json:"available,omitempty"`
	// Utilization is the allocated share between 0 and 1, for example 0.2500.
	Utilization string `json:"utilization,omitempty"`
	// LargestFreePrefix is the length of the largest range that is still
	// free: 20 means that a /20 fits. Unset when nothing is free.
	LargestFreePrefix *int64 `json:"largestFreePrefix,omitempty"`
}

// ── Org ────────────────────────────────────────────────────────────────────

// OrgParameters are the configurable fields of an Org.
type OrgParameters struct {
	// Name of the org: a lower-case DNS name, unique on the server.
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`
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

	// Hyperscaler is the slug of the cloud provider the org allocates for,
	// for example aws, azure or gcp. It must be enabled on the server.
	// +crossplane:generate:reference:type=github.com/Nevana/provider-cloudipam/apis/catalog/v1alpha1.Hyperscaler
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`
	// +optional
	Hyperscaler *string `json:"hyperscaler,omitempty"`

	// HyperscalerRef references a Hyperscaler to set hyperscaler.
	// +optional
	HyperscalerRef *xpv2.NamespacedReference `json:"hyperscalerRef,omitempty"`

	// HyperscalerSelector selects a Hyperscaler to set hyperscaler.
	// +optional
	HyperscalerSelector *xpv2.NamespacedSelector `json:"hyperscalerSelector,omitempty"`

	// Labels are free-form key-value pairs.
	// +kubebuilder:validation:MaxProperties=64
	// +optional
	Labels map[string]string `json:"labels,omitempty"`

	// DeletionProtection makes the server refuse to delete the org, also when
	// a delete cascades to it.
	// +optional
	DeletionProtection *bool `json:"deletionProtection,omitempty"`

	// RecursiveDelete deletes blocks, stages and subnetworks with the org.
	// Off by default: the server refuses to delete an org that has blocks.
	// +optional
	RecursiveDelete *bool `json:"recursiveDelete,omitempty"`
}

// OrgObservation are the observable fields of an Org.
type OrgObservation struct {
	Meta `json:",inline"`

	Name               string            `json:"name,omitempty"`
	DisplayName        string            `json:"displayName,omitempty"`
	Description        string            `json:"description,omitempty"`
	Hyperscaler        string            `json:"hyperscaler,omitempty"`
	Labels             map[string]string `json:"labels,omitempty"`
	DeletionProtection bool              `json:"deletionProtection,omitempty"`
	// BlockCount is the number of blocks of the org.
	BlockCount int64 `json:"blockCount,omitempty"`
}

// ── Block ──────────────────────────────────────────────────────────────────

// BlockParameters are the configurable fields of a Block.
type BlockParameters struct {
	// OrgID is the ID of the org that owns the block.
	// +crossplane:generate:reference:type=Org
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="orgId is immutable"
	// +optional
	OrgID *string `json:"orgId,omitempty"`

	// OrgIDRef references an Org to set orgId.
	// +optional
	OrgIDRef *xpv2.NamespacedReference `json:"orgIdRef,omitempty"`

	// OrgIDSelector selects an Org to set orgId.
	// +optional
	OrgIDSelector *xpv2.NamespacedSelector `json:"orgIdSelector,omitempty"`

	// Name of the block, a slug unique within the org.
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`
	// +optional
	Name *string `json:"name,omitempty"`

	// CIDR is the address range, for example 10.0.0.0/8. A change is applied
	// in place; the server refuses one that would orphan a stage.
	// +kubebuilder:validation:MaxLength=49
	// +optional
	CIDR *string `json:"cidr,omitempty"`

	// Description is free text.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Description *string `json:"description,omitempty"`

	// Labels are free-form key-value pairs.
	// +kubebuilder:validation:MaxProperties=64
	// +optional
	Labels map[string]string `json:"labels,omitempty"`

	// DeletionProtection makes the server refuse to delete the block. When
	// unset, the server's protect_new_blocks setting decides.
	// +optional
	DeletionProtection *bool `json:"deletionProtection,omitempty"`

	// RecursiveDelete deletes stages and subnetworks with the block.
	// +optional
	RecursiveDelete *bool `json:"recursiveDelete,omitempty"`
}

// BlockObservation are the observable fields of a Block.
type BlockObservation struct {
	Meta `json:",inline"`

	OrgID              string            `json:"orgId,omitempty"`
	Name               string            `json:"name,omitempty"`
	CIDR               string            `json:"cidr,omitempty"`
	Description        string            `json:"description,omitempty"`
	Labels             map[string]string `json:"labels,omitempty"`
	DeletionProtection bool              `json:"deletionProtection,omitempty"`
	// Capacity is unset when the token may not read the children.
	Capacity *Capacity `json:"capacity,omitempty"`
}

// ── Stage ──────────────────────────────────────────────────────────────────

// StageParameters are the configurable fields of a Stage.
// +kubebuilder:validation:XValidation:rule="!(has(self.cidr) && has(self.prefixLength))",message="cidr and prefixLength are mutually exclusive"
type StageParameters struct {
	// BlockID is the ID of the block the stage is carved out of.
	// +crossplane:generate:reference:type=Block
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="blockId is immutable"
	// +optional
	BlockID *string `json:"blockId,omitempty"`

	// BlockIDRef references a Block to set blockId.
	// +optional
	BlockIDRef *xpv2.NamespacedReference `json:"blockIdRef,omitempty"`

	// BlockIDSelector selects a Block to set blockId.
	// +optional
	BlockIDSelector *xpv2.NamespacedSelector `json:"blockIdSelector,omitempty"`

	// Name of the stage, a slug unique within the block. Defaults to
	// metadata.name.
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`
	// +optional
	Name *string `json:"name,omitempty"`

	// StageType is the slug of the stage type, for example dev or prod.
	// +crossplane:generate:reference:type=github.com/Nevana/provider-cloudipam/apis/catalog/v1alpha1.StageType
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`
	// +optional
	StageType *string `json:"stageType,omitempty"`

	// StageTypeRef references a StageType to set stageType.
	// +optional
	StageTypeRef *xpv2.NamespacedReference `json:"stageTypeRef,omitempty"`

	// StageTypeSelector selects a StageType to set stageType.
	// +optional
	StageTypeSelector *xpv2.NamespacedSelector `json:"stageTypeSelector,omitempty"`

	// CIDR is the address range. Set it, or set prefixLength to let the
	// server pick a free range. A change is applied in place.
	// +kubebuilder:validation:MaxLength=49
	// +optional
	CIDR *string `json:"cidr,omitempty"`

	// PrefixLength lets the server allocate the lowest free range of this
	// length on create. The allocated range is in status.atProvider.cidr.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=128
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="prefixLength is immutable"
	// +optional
	PrefixLength *int64 `json:"prefixLength,omitempty"`

	// Description is free text.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Description *string `json:"description,omitempty"`

	// Labels are free-form key-value pairs.
	// +kubebuilder:validation:MaxProperties=64
	// +optional
	Labels map[string]string `json:"labels,omitempty"`

	// DeletionProtection makes the server refuse to delete the stage.
	// +optional
	DeletionProtection *bool `json:"deletionProtection,omitempty"`

	// RecursiveDelete deletes subnetworks with the stage.
	// +optional
	RecursiveDelete *bool `json:"recursiveDelete,omitempty"`
}

// StageObservation are the observable fields of a Stage.
type StageObservation struct {
	Meta `json:",inline"`

	BlockID            string            `json:"blockId,omitempty"`
	Name               string            `json:"name,omitempty"`
	StageType          string            `json:"stageType,omitempty"`
	CIDR               string            `json:"cidr,omitempty"`
	Description        string            `json:"description,omitempty"`
	Labels             map[string]string `json:"labels,omitempty"`
	DeletionProtection bool              `json:"deletionProtection,omitempty"`
	// Capacity is unset when the token may not read the children.
	Capacity *Capacity `json:"capacity,omitempty"`
}

// ── Subnetwork ─────────────────────────────────────────────────────────────

// SubnetworkParameters are the configurable fields of a Subnetwork.
// +kubebuilder:validation:XValidation:rule="!(has(self.cidr) && has(self.prefixLength))",message="cidr and prefixLength are mutually exclusive"
type SubnetworkParameters struct {
	// StageID is the ID of the stage the subnetwork is allocated from.
	// +crossplane:generate:reference:type=Stage
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="stageId is immutable"
	// +optional
	StageID *string `json:"stageId,omitempty"`

	// StageIDRef references a Stage to set stageId.
	// +optional
	StageIDRef *xpv2.NamespacedReference `json:"stageIdRef,omitempty"`

	// StageIDSelector selects a Stage to set stageId.
	// +optional
	StageIDSelector *xpv2.NamespacedSelector `json:"stageIdSelector,omitempty"`

	// Name of the subnetwork, a slug unique within the stage.
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`
	// +optional
	Name *string `json:"name,omitempty"`

	// SubnetType is the slug of the subnet type, for example internal.
	// +crossplane:generate:reference:type=github.com/Nevana/provider-cloudipam/apis/catalog/v1alpha1.SubnetType
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`
	// +optional
	SubnetType *string `json:"subnetType,omitempty"`

	// SubnetTypeRef references a SubnetType to set subnetType.
	// +optional
	SubnetTypeRef *xpv2.NamespacedReference `json:"subnetTypeRef,omitempty"`

	// SubnetTypeSelector selects a SubnetType to set subnetType.
	// +optional
	SubnetTypeSelector *xpv2.NamespacedSelector `json:"subnetTypeSelector,omitempty"`

	// CIDR is the address range. Set it, or set prefixLength to let the
	// server pick a free range. A change is applied in place.
	// +kubebuilder:validation:MaxLength=49
	// +optional
	CIDR *string `json:"cidr,omitempty"`

	// PrefixLength lets the server allocate the lowest free range of this
	// length on create. The allocated range is in status.atProvider.cidr.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=128
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="prefixLength is immutable"
	// +optional
	PrefixLength *int64 `json:"prefixLength,omitempty"`

	// Region is the cloud region of the subnetwork.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Region *string `json:"region,omitempty"`

	// CloudRef identifies the cloud network object that uses this
	// subnetwork (an ARN, Azure resource ID or GCP self-link).
	// +kubebuilder:validation:MaxLength=512
	// +optional
	CloudRef *string `json:"cloudRef,omitempty"`

	// Description is free text.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Description *string `json:"description,omitempty"`

	// Labels are free-form key-value pairs.
	// +kubebuilder:validation:MaxProperties=64
	// +optional
	Labels map[string]string `json:"labels,omitempty"`
}

// SubnetworkObservation are the observable fields of a Subnetwork.
type SubnetworkObservation struct {
	Meta `json:",inline"`

	StageID     string            `json:"stageId,omitempty"`
	Name        string            `json:"name,omitempty"`
	SubnetType  string            `json:"subnetType,omitempty"`
	CIDR        string            `json:"cidr,omitempty"`
	Region      string            `json:"region,omitempty"`
	CloudRef    string            `json:"cloudRef,omitempty"`
	Description string            `json:"description,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
	// TotalAddresses in the range, as a decimal string (IPv6-safe).
	TotalAddresses string `json:"totalAddresses,omitempty"`
	// UsableAddresses is the total minus the addresses the hyperscaler reserves.
	UsableAddresses string `json:"usableAddresses,omitempty"`
	// SecondaryRangeCount is the number of secondary ranges.
	SecondaryRangeCount int64 `json:"secondaryRangeCount,omitempty"`
}

// ── SecondaryRange ─────────────────────────────────────────────────────────

// SecondaryRangeParameters are the configurable fields of a SecondaryRange.
type SecondaryRangeParameters struct {
	// SubnetworkID is the ID of the subnetwork the range belongs to.
	// +crossplane:generate:reference:type=Subnetwork
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="subnetworkId is immutable"
	// +optional
	SubnetworkID *string `json:"subnetworkId,omitempty"`

	// SubnetworkIDRef references a Subnetwork to set subnetworkId.
	// +optional
	SubnetworkIDRef *xpv2.NamespacedReference `json:"subnetworkIdRef,omitempty"`

	// SubnetworkIDSelector selects a Subnetwork to set subnetworkId.
	// +optional
	SubnetworkIDSelector *xpv2.NamespacedSelector `json:"subnetworkIdSelector,omitempty"`

	// Name of the range, a slug unique within the subnetwork.
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`
	// +optional
	Name *string `json:"name,omitempty"`

	// Kind of the range.
	// +kubebuilder:validation:Enum=pods;services
	// +optional
	Kind *string `json:"kind,omitempty"`

	// CIDR is the address range.
	// +kubebuilder:validation:MaxLength=49
	// +optional
	CIDR *string `json:"cidr,omitempty"`

	// Description is free text.
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Description *string `json:"description,omitempty"`

	// Labels are free-form key-value pairs.
	// +kubebuilder:validation:MaxProperties=64
	// +optional
	Labels map[string]string `json:"labels,omitempty"`
}

// SecondaryRangeObservation are the observable fields of a SecondaryRange.
type SecondaryRangeObservation struct {
	Meta `json:",inline"`

	SubnetworkID   string            `json:"subnetworkId,omitempty"`
	Name           string            `json:"name,omitempty"`
	Kind           string            `json:"kind,omitempty"`
	CIDR           string            `json:"cidr,omitempty"`
	Description    string            `json:"description,omitempty"`
	Labels         map[string]string `json:"labels,omitempty"`
	TotalAddresses string            `json:"totalAddresses,omitempty"`
}
