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

// Package admin reconciles the global settings of cloud-ipam.
package admin

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ctrl "sigs.k8s.io/controller-runtime"

	v1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/admin/v1alpha1"
	"github.com/Nevana/provider-cloud-ipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/mr"
)

// Setup adds the Settings controller.
func Setup(mgr ctrl.Manager, o mr.Options) error {
	return mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.Settings]{
		GVK: v1alpha1.SettingsGroupVersionKind, GroupKind: v1alpha1.SettingsGroupKind,
		Object: &v1alpha1.Settings{}, List: &v1alpha1.SettingsList{}, ExternalNameIsName: true, Deterministic: true,
		External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.Settings] { return &external{c: c} },
	})
}

// field binds one setting of the spec to its API name. kind is s (string),
// f (decimal number kept as a string), i (integer) or b (bool).
type field struct {
	json string
	kind byte
	str  func(*v1alpha1.SettingsParameters) **string
	num  func(*v1alpha1.SettingsParameters) **int64
	flag func(*v1alpha1.SettingsParameters) **bool
}

func s(j string, f func(*v1alpha1.SettingsParameters) **string) field {
	return field{json: j, kind: 's', str: f}
}
func f(j string, f func(*v1alpha1.SettingsParameters) **string) field {
	return field{json: j, kind: 'f', str: f}
}
func i(j string, f func(*v1alpha1.SettingsParameters) **int64) field {
	return field{json: j, kind: 'i', num: f}
}
func b(j string, f func(*v1alpha1.SettingsParameters) **bool) field {
	return field{json: j, kind: 'b', flag: f}
}

type sp = v1alpha1.SettingsParameters

var fields = []field{
	f("utilization_warning_threshold", func(p *sp) **string { return &p.UtilizationWarningThreshold }),
	f("utilization_critical_threshold", func(p *sp) **string { return &p.UtilizationCriticalThreshold }),
	i("alert_eval_interval_seconds", func(p *sp) **int64 { return &p.AlertEvalIntervalSeconds }),
	i("audit_retention_days", func(p *sp) **int64 { return &p.AuditRetentionDays }),
	i("trash_retention_days", func(p *sp) **int64 { return &p.TrashRetentionDays }),
	i("capacity_exhaustion_alert_days", func(p *sp) **int64 { return &p.CapacityExhaustionAlertDays }),
	b("protect_new_blocks", func(p *sp) **bool { return &p.ProtectNewBlocks }),
	b("require_mfa_local_admins", func(p *sp) **bool { return &p.RequireMFALocalAdmins }),
	b("webhook_allow_private_targets", func(p *sp) **bool { return &p.WebhookAllowPrivateTargets }),
	s("alertmanager_url", func(p *sp) **string { return &p.AlertmanagerURL }),
	s("elastic_url", func(p *sp) **string { return &p.ElasticURL }),
	s("elastic_index", func(p *sp) **string { return &p.ElasticIndex }),
	s("elastic_api_key_env", func(p *sp) **string { return &p.ElasticAPIKeyEnv }),
	s("splunk_hec_url", func(p *sp) **string { return &p.SplunkHECURL }),
	s("splunk_token_env", func(p *sp) **string { return &p.SplunkTokenEnv }),
	s("splunk_index", func(p *sp) **string { return &p.SplunkIndex }),
	s("splunk_sourcetype", func(p *sp) **string { return &p.SplunkSourcetype }),
	i("log_export_batch_size", func(p *sp) **int64 { return &p.LogExportBatchSize }),
	i("log_export_interval_seconds", func(p *sp) **int64 { return &p.LogExportIntervalSeconds }),
}

type external struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func num(v any) float64 {
	n, _ := v.(float64)
	return n
}

func str(v any) string {
	t, _ := v.(string)
	return t
}

// Observe reads the settings; they always exist, so Create is never called.
func (e *external) Observe(ctx context.Context, cr *v1alpha1.Settings) (managed.ExternalObservation, error) {
	if meta.WasDeleted(cr) { // nothing is deleted on the server; report it gone so the finalizer is removed
		return managed.ExternalObservation{}, nil
	}
	obj, err := cloudipam.Get[map[string]any](ctx, e.c, "/v1/settings")
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe settings")
	}
	o := *obj
	var managedFields []string
	for _, m := range asList(o["managed_fields"]) {
		managedFields = append(managedFields, fmt.Sprint(m))
	}
	cr.Status.AtProvider = v1alpha1.SettingsObservation{Revision: int64(num(o["revision"])), UpdatedAt: str(o["updated_at"]), ManagedFields: managedFields}

	p := &cr.Spec.ForProvider
	li := false
	for _, fl := range fields {
		v, ok := o[fl.json]
		if !ok || v == nil {
			continue
		}
		switch fl.kind {
		case 's':
			li = mr.LateInitStr(fl.str(p), str(v)) || li
		case 'f':
			li = mr.LateInitStr(fl.str(p), strconv.FormatFloat(num(v), 'f', -1, 64)) || li
		case 'i':
			if *fl.num(p) == nil { // zero is a meaningful setting here (for example "keep forever")
				n := int64(num(v))
				*fl.num(p), li = &n, true
			}
		case 'b':
			if *fl.flag(p) == nil {
				t, _ := v.(bool)
				*fl.flag(p), li = &t, true
			}
		}
	}
	d, err := diff(p, o)
	if err != nil {
		return managed.ExternalObservation{}, err
	}
	cr.SetConditions(xpv2.Available())
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(), ResourceLateInitialized: li, Diff: d.String()}, nil
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// diff compares the managed settings with the server's values.
func diff(p *v1alpha1.SettingsParameters, o map[string]any) (*mr.Diff, error) {
	d := mr.NewDiff()
	for _, fl := range fields {
		switch fl.kind {
		case 's':
			d.Str(fl.json, fl.json, *fl.str(p), str(o[fl.json]))
		case 'f':
			want := *fl.str(p)
			if want == nil {
				continue
			}
			w, err := strconv.ParseFloat(*want, 64)
			if err != nil {
				return nil, errors.Wrapf(err, "%s is not a number", fl.json)
			}
			got, present := o[fl.json].(float64)
			d.Float(fl.json, fl.json, &w, got, present)
		case 'i':
			d.Int(fl.json, fl.json, *fl.num(p), int64(num(o[fl.json])))
		case 'b':
			t, _ := o[fl.json].(bool)
			d.Bool(fl.json, fl.json, *fl.flag(p), t)
		}
	}
	return d, nil
}

func (e *external) Create(ctx context.Context, cr *v1alpha1.Settings) (managed.ExternalCreation, error) {
	_, err := e.Update(ctx, cr)
	return managed.ExternalCreation{}, err
}

func (e *external) Update(ctx context.Context, cr *v1alpha1.Settings) (managed.ExternalUpdate, error) {
	obj, err := cloudipam.Get[map[string]any](ctx, e.c, "/v1/settings")
	if err != nil {
		return managed.ExternalUpdate{}, errors.Wrap(err, "cannot read settings")
	}
	d, err := diff(&cr.Spec.ForProvider, *obj)
	if err != nil || d.UpToDate() {
		return managed.ExternalUpdate{}, err
	}
	err = e.c.Do(ctx, http.MethodPatch, "/v1/settings", d.Body, int64(num((*obj)["revision"])), nil)
	return managed.ExternalUpdate{}, errors.Wrap(err, "cannot update settings")
}

// Delete leaves the server's settings as they are: there is nothing to delete.
func (e *external) Delete(_ context.Context, cr *v1alpha1.Settings) (managed.ExternalDelete, error) {
	cr.SetConditions(xpv2.Deleting())
	return managed.ExternalDelete{}, nil
}
