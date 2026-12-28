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

// SettingsParameters are the global settings to manage. A setting left unset
// is not managed: it keeps the server's value and is copied into the spec
// (late initialization). An empty text clears alertmanagerUrl, elasticUrl,
// elasticApiKeyEnv, splunkHecUrl, splunkTokenEnv and splunkIndex. Settings fixed by the deployment
// (IPAM_MANAGED_SETTINGS) cannot be changed. Webhooks have a kind of their own.
// Create at most one Settings object per server; it needs an admin token.
type SettingsParameters struct {
	// UtilizationWarningThreshold is the share of used addresses that raises
	// a warning: a decimal number between 0 and 1, exclusive, for example "0.8".
	// +kubebuilder:validation:Pattern=`^0?\.[0-9]+$`
	// +optional
	UtilizationWarningThreshold *string `json:"utilizationWarningThreshold,omitempty"`

	// UtilizationCriticalThreshold is the share that raises a critical alert:
	// a decimal number greater than the warning threshold and at most 1.
	// +kubebuilder:validation:Pattern=`^(0?\.[0-9]+|1(\.0+)?)$`
	// +optional
	UtilizationCriticalThreshold *string `json:"utilizationCriticalThreshold,omitempty"`

	// AlertEvalIntervalSeconds is the time between alert evaluations.
	// +kubebuilder:validation:Minimum=10
	// +kubebuilder:validation:Maximum=3600
	// +optional
	AlertEvalIntervalSeconds *int64 `json:"alertEvalIntervalSeconds,omitempty"`

	// AuditRetentionDays is how long audit events are kept; 0 keeps them forever.
	// +kubebuilder:validation:Minimum=0
	// +optional
	AuditRetentionDays *int64 `json:"auditRetentionDays,omitempty"`

	// TrashRetentionDays is how long a deleted org, block or stage can be
	// restored; 0 deletes at once.
	// +kubebuilder:validation:Minimum=0
	// +optional
	TrashRetentionDays *int64 `json:"trashRetentionDays,omitempty"`

	// CapacityExhaustionAlertDays warns when a block or stage is forecast to be
	// full within this many days; 0 turns it off.
	// +kubebuilder:validation:Minimum=0
	// +optional
	CapacityExhaustionAlertDays *int64 `json:"capacityExhaustionAlertDays,omitempty"`

	// InviteValidHours is how long a mailed invitation is valid. It needs a
	// cloudipam 0.1.0-alpha.6 or newer.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=720
	// +optional
	InviteValidHours *int64 `json:"inviteValidHours,omitempty"`

	// DashboardDefaultLayout is the dashboard of users who have not arranged
	// their own; an empty list is the built-in one.
	// +kubebuilder:validation:MaxItems=32
	// +optional
	DashboardDefaultLayout *[]DashboardPanel `json:"dashboardDefaultLayout,omitempty"`

	// ProtectNewBlocks gives new blocks deletion protection unless the create
	// request says otherwise.
	// +optional
	ProtectNewBlocks *bool `json:"protectNewBlocks,omitempty"`

	// RequireMFALocalAdmins makes local super admins set up two-factor sign-in.
	// +optional
	RequireMFALocalAdmins *bool `json:"requireMfaLocalAdmins,omitempty"`

	// WebhookAllowPrivateTargets lets webhooks reach private, loopback and
	// link-local addresses.
	// +optional
	WebhookAllowPrivateTargets *bool `json:"webhookAllowPrivateTargets,omitempty"`

	// AlertmanagerURL is the base URL of an Alertmanager to push alerts to.
	// +optional
	AlertmanagerURL *string `json:"alertmanagerUrl,omitempty"`

	// ElasticURL is the base URL of Elasticsearch for the audit log export.
	// +optional
	ElasticURL *string `json:"elasticUrl,omitempty"`

	// ElasticIndex is the Elastic index or data stream.
	// +kubebuilder:validation:MinLength=1
	// +optional
	ElasticIndex *string `json:"elasticIndex,omitempty"`

	// ElasticAPIKeyEnv names the server variable holding the Elastic API key
	// (IPAM_LOG_EXPORT_...).
	// +optional
	ElasticAPIKeyEnv *string `json:"elasticApiKeyEnv,omitempty"`

	// SplunkHECURL is the Splunk HTTP Event Collector base URL.
	// +optional
	SplunkHECURL *string `json:"splunkHecUrl,omitempty"`

	// SplunkTokenEnv names the server variable holding the HEC token
	// (IPAM_LOG_EXPORT_...).
	// +optional
	SplunkTokenEnv *string `json:"splunkTokenEnv,omitempty"`

	// SplunkIndex is the Splunk index; unset uses the token's default.
	// +optional
	SplunkIndex *string `json:"splunkIndex,omitempty"`

	// SplunkSourcetype is the Splunk sourcetype.
	// +kubebuilder:validation:MinLength=1
	// +optional
	SplunkSourcetype *string `json:"splunkSourcetype,omitempty"`

	// LogExportBatchSize is the number of audit events per request to a sink.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=5000
	// +optional
	LogExportBatchSize *int64 `json:"logExportBatchSize,omitempty"`

	// LogExportIntervalSeconds is the time between export rounds.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=3600
	// +optional
	LogExportIntervalSeconds *int64 `json:"logExportIntervalSeconds,omitempty"`
}

// SettingsObservation are the observable fields of Settings.
type SettingsObservation struct {
	// Revision of the settings, sent as If-Match on update.
	Revision int64 `json:"revision,omitempty"`
	// UpdatedAt is when the settings were last changed.
	UpdatedAt string `json:"updatedAt,omitempty"`
	// ManagedFields are the settings fixed by the deployment.
	ManagedFields []string `json:"managedFields,omitempty"`
}

// DashboardPanel is one panel on the dashboard, a grid of 12 columns.
type DashboardPanel struct {
	// Panel is the name of the panel, for example "Total capacity".
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=64
	Panel string `json:"panel"`
	// X is the column of the left edge.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=11
	X int64 `json:"x"`
	// Y is the row of the top edge.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=1000
	Y int64 `json:"y"`
	// W is the width in columns.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=12
	W int64 `json:"w"`
	// H is the height in rows.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100
	H int64 `json:"h"`
}

// WebhookParameters are the configurable fields of a Webhook. The URL and the
// signing secret stay on the server; the fields name the variables that hold
// them. The external name is the name of the target.
// +kubebuilder:validation:XValidation:rule="!has(self.kind) || self.kind != 'email' || (!has(self.urlEnv) && !has(self.secretEnv))",message="the kind email has recipients instead of urlEnv and secretEnv"
// +kubebuilder:validation:XValidation:rule="!has(self.kind) || self.kind == 'email' || (!has(self.recipients) && !has(self.digest))",message="only the kind email has recipients and digest"
type WebhookParameters struct {
	// Kind of the target: slack, teams (a Workflows webhook), json (a signed
	// request) or email. The kind email needs cloudipam 0.1.0-alpha.5 or newer
	// with a mail server.
	// +kubebuilder:validation:Enum=slack;teams;json;email
	// +optional
	Kind *string `json:"kind,omitempty"`

	// URLEnv names the server variable that holds the URL (IPAM_WEBHOOK_...).
	// Every kind but email needs it.
	// +kubebuilder:validation:Pattern=`^IPAM_WEBHOOK_[A-Z0-9_]{1,115}$`
	// +optional
	URLEnv *string `json:"urlEnv,omitempty"`

	// SecretEnv names the server variable that holds the signing secret
	// (IPAM_WEBHOOK_...). The kind json needs it. An empty text removes it.
	// +kubebuilder:validation:Pattern=`^(IPAM_WEBHOOK_[A-Z0-9_]{1,115})?$`
	// +optional
	SecretEnv *string `json:"secretEnv,omitempty"`

	// Recipients are the e-mail addresses that the kind email sends to.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=50
	// +optional
	Recipients []string `json:"recipients,omitempty"`

	// Digest sends one mail for all events since the last one, instead of one
	// per event. Only for the kind email. It needs cloudipam 0.1.0-alpha.6 or
	// newer.
	// +optional
	Digest *bool `json:"digest,omitempty"`

	// Events to send; an empty list sends all.
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:Enum=alert.firing;alert.resolved;alert.silenced;alert.unsilenced;overlap.detected;node.created;node.deleted
	// +optional
	Events []string `json:"events,omitzero"`

	// Enabled is false to pause the target. New targets are enabled.
	// +optional
	Enabled *bool `json:"enabled,omitempty"`
}

// WebhookObservation are the observable fields of a Webhook.
type WebhookObservation struct {
	// Name of the target on the server.
	Name string `json:"name,omitempty"`
	// Kind of the target.
	Kind string `json:"kind,omitempty"`
	// Enabled is false while the target is paused.
	Enabled bool `json:"enabled,omitempty"`
	// URLConfigured is true when the server has the variable with the URL, or
	// a mail server for the kind email.
	URLConfigured bool `json:"urlConfigured,omitempty"`
	// SecretConfigured is true when the server has the variable with the
	// signing secret.
	SecretConfigured bool `json:"secretConfigured,omitempty"`
	// LastError is the last delivery error.
	LastError string `json:"lastError,omitempty"`
}
