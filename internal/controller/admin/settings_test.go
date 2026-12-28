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

package admin

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/admin/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam/fakeipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr/mrtest"
)

func TestSettings(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &external{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Settings{Spec: v1alpha1.SettingsSpec{ForProvider: v1alpha1.SettingsParameters{
		UtilizationWarningThreshold: mrtest.Ptr("0.80"), // equal to the server's 0.8: no update
		ProtectNewBlocks:            mrtest.Ptr(true),
	}}}
	r := mrtest.Converge(t, e, cr)
	if r.Creates != 0 || r.Updates != 1 {
		t.Fatalf("%+v", r)
	}
	patch := f.Requests[len(f.Requests)-2]
	if patch.Method != "PATCH" || patch.IfMatch != `"1"` || !cmp.Equal(patch.Body, map[string]any{"protect_new_blocks": true}) {
		t.Errorf("patch = %+v", patch)
	}
	p := cr.Spec.ForProvider
	if mrtest.Deref(p.AuditRetentionDays) != 0 || p.AuditRetentionDays == nil || mrtest.Deref(p.ElasticIndex) != "ipam-audit" ||
		mrtest.Deref(p.UtilizationCriticalThreshold) != "0.95" {
		t.Errorf("not late-initialized: %+v", p)
	}

	cr.Spec.ForProvider.UtilizationCriticalThreshold = mrtest.Ptr("0.9")
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 || f.Settings["utilization_critical_threshold"] != 0.9 {
		t.Errorf("%+v, server %v", r, f.Settings["utilization_critical_threshold"])
	}

	// Deleting leaves the server alone and reports the resource gone.
	cr.SetDeletionTimestamp(&metav1.Time{Time: time.Now()})
	if _, err := e.Delete(context.Background(), cr); err != nil {
		t.Fatal(err)
	}
	if obs, _ := e.Observe(context.Background(), cr); obs.ResourceExists {
		t.Error("still exists after delete")
	}
	if f.Settings["protect_new_blocks"] != true {
		t.Error("server value changed by delete")
	}
}

func TestClearSettings(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &external{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Settings{}
	for name, p := range map[string]**string{
		"alertmanager_url": &cr.Spec.ForProvider.AlertmanagerURL, "elastic_url": &cr.Spec.ForProvider.ElasticURL,
		"elastic_api_key_env": &cr.Spec.ForProvider.ElasticAPIKeyEnv, "splunk_hec_url": &cr.Spec.ForProvider.SplunkHECURL,
		"splunk_token_env": &cr.Spec.ForProvider.SplunkTokenEnv, "splunk_index": &cr.Spec.ForProvider.SplunkIndex,
	} {
		for _, v := range []string{"one", "", "two"} {
			*p = &v
			r := mrtest.Converge(t, e, cr)
			if got := f.Settings[name]; r.Updates != 1 || v == "" && got != nil || v != "" && got != v {
				t.Errorf("%s = %q: %+v, server %v", name, v, r, got)
			}
			if r := mrtest.Converge(t, e, cr); r.Updates != 0 {
				t.Errorf("%s = %q is sent again", name, v)
			}
		}
	}
}

func TestDashboardAndInvites(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &external{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Settings{}
	p := &cr.Spec.ForProvider
	mrtest.Converge(t, e, cr)
	if mrtest.Deref(p.InviteValidHours) != 24 || p.DashboardDefaultLayout != nil {
		t.Errorf("late-initialized: %v, %v", p.InviteValidHours, p.DashboardDefaultLayout)
	}
	p.InviteValidHours = mrtest.Ptr[int64](48)
	p.DashboardDefaultLayout = &[]v1alpha1.DashboardPanel{{Panel: "Total capacity", W: 6, H: 2}}
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 || f.Settings["invite_valid_hours"] != 48.0 {
		t.Errorf("%+v, server %v", r, f.Settings)
	}
	want := []any{map[string]any{"panel": "Total capacity", "x": 0.0, "y": 0.0, "w": 6.0, "h": 2.0}}
	if d := cmp.Diff(want, f.Settings["dashboard_default_layout"]); d != "" {
		t.Error(d)
	}
	f.Settings["dashboard_default_layout"] = []any{map[string]any{"panel": "Active alerts", "x": 0.0, "y": 0.0, "w": 6.0, "h": 2.0}}
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Errorf("a change on the server stays: %+v", r)
	}
	p.DashboardDefaultLayout = &[]v1alpha1.DashboardPanel{}
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 || f.Settings["dashboard_default_layout"] != nil {
		t.Errorf("not cleared: %+v, server %v", r, f.Settings["dashboard_default_layout"])
	}
}

// A server that is too old, or a token that is no super admin.
func TestSettingNotReturned(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	delete(f.Settings, "invite_valid_hours")
	delete(f.Settings, "audit_retention_days")
	delete(f.Settings, "dashboard_default_layout")
	e := &external{c: mrtest.Client(t, f)}
	mrtest.Converge(t, e, &v1alpha1.Settings{})
	for name, p := range map[string]v1alpha1.SettingsParameters{
		"invite_valid_hours":       {InviteValidHours: mrtest.Ptr[int64](48)},
		"audit_retention_days":     {AuditRetentionDays: mrtest.Ptr[int64](0)},
		"dashboard_default_layout": {DashboardDefaultLayout: &[]v1alpha1.DashboardPanel{}},
	} {
		cr := &v1alpha1.Settings{Spec: v1alpha1.SettingsSpec{ForProvider: p}}
		if _, err := e.Observe(context.Background(), cr); err == nil || !strings.Contains(err.Error(), "does not return the setting "+name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
