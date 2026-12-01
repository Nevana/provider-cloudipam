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

package admin

import (
	"context"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/admin/v1alpha1"
	"github.com/Nevana/provider-cloud-ipam/internal/clients/cloudipam/fakeipam"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/mr/mrtest"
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
