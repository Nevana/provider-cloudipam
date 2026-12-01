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

package ipam

import (
	"context"
	"errors"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/ipam/v1alpha1"
	"github.com/Nevana/provider-cloud-ipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloud-ipam/internal/clients/cloudipam/fakeipam"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/mr"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/mr/mrtest"
)

var ptr = mrtest.Ptr[string]

func newOrg(name string) *v1alpha1.Org {
	return &v1alpha1.Org{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "team-a"},
		Spec: v1alpha1.OrgSpec{ForProvider: v1alpha1.OrgParameters{Name: ptr(name), Hyperscaler: ptr("aws")}}}
}

func TestOrgLifecycle(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &orgExternal{c: mrtest.Client(t, f)}
	cr := newOrg("acme")
	cr.Spec.ForProvider.Labels = map[string]string{"team": "net"}

	r := mrtest.Converge(t, e, cr)
	id := meta.GetExternalName(cr)
	if r.Creates != 1 || id == "" {
		t.Fatalf("creates = %d, external name %q", r.Creates, id)
	}
	if cr.Status.AtProvider.ID != id || cr.Status.AtProvider.Revision != 1 || cr.Status.AtProvider.Labels["team"] != "net" {
		t.Errorf("status = %+v", cr.Status.AtProvider)
	}
	// The server's empty description is not copied: only values that carry information are.
	if cr.Spec.ForProvider.Description != nil {
		t.Errorf("description late-initialized to %q", *cr.Spec.ForProvider.Description)
	}

	// A change in the spec is patched with the observed revision as If-Match.
	cr.Spec.ForProvider.DisplayName = ptr("ACME")
	cr.Spec.ForProvider.Labels = map[string]string{}
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 || r.Creates != 0 {
		t.Fatalf("updates = %d creates = %d", r.Updates, r.Creates)
	}
	last := f.Requests[len(f.Requests)-2] // PATCH, then the final GET
	if last.Method != "PATCH" || last.IfMatch != `"1"` || !cmp.Equal(last.Body, map[string]any{"display_name": "ACME", "labels": map[string]any{}}) {
		t.Errorf("patch = %+v", last)
	}

	// Drift on the server is corrected.
	f.Mu.Lock()
	f.Objects["org"][id]["display_name"] = "changed"
	f.Mu.Unlock()
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Errorf("drift not corrected: %+v", r)
	}

	// Deleted outside Kubernetes: created again.
	f.Mu.Lock()
	delete(f.Objects["org"], id)
	f.Mu.Unlock()
	if r := mrtest.Converge(t, e, cr); r.Creates != 1 || meta.GetExternalName(cr) == id {
		t.Errorf("not recreated: %+v", r)
	}

	if _, err := e.Delete(context.Background(), cr); err != nil {
		t.Fatal(err)
	}
	if obs, _ := e.Observe(context.Background(), cr); obs.ResourceExists {
		t.Error("still exists after Delete")
	}
	if _, err := e.Delete(context.Background(), cr); err != nil {
		t.Errorf("a second Delete (404) must succeed: %v", err)
	}
}

func TestOrgAdoptsByName(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	id := f.Put("org", map[string]any{"name": "acme", "hyperscaler": "aws", "display_name": "ACME", "description": "", "labels": map[string]any{}})
	f.Put("org", map[string]any{"name": "acme-two", "hyperscaler": "aws"})
	e := &orgExternal{c: mrtest.Client(t, f)}
	cr := newOrg("acme")
	obs, err := e.Observe(context.Background(), cr)
	if err != nil {
		t.Fatal(err)
	}
	if !obs.ResourceExists || !obs.ResourceLateInitialized || meta.GetExternalName(cr) != id {
		t.Fatalf("obs = %+v, external name %q", obs, meta.GetExternalName(cr))
	}
	if dn := cr.Spec.ForProvider.DisplayName; dn == nil || *dn != "ACME" {
		t.Errorf("displayName not late-initialized: %v", dn)
	}
	if f.Count("POST", ".") != 0 {
		t.Error("an existing org was created again")
	}
}

func TestStageAllocatesWithPrefixLength(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	org := f.Put("org", map[string]any{"name": "acme"})
	block := f.Put("block", map[string]any{"org_id": org, "name": "main", "cidr": "10.0.0.0/8"})
	e := &stageExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Stage{Spec: v1alpha1.StageSpec{ForProvider: v1alpha1.StageParameters{
		BlockID: ptr(block), StageType: ptr("prod"), PrefixLength: mrtest.Ptr[int64](16)}}}
	mrtest.Converge(t, e, cr)
	if cr.Status.AtProvider.CIDR == "" || cr.Spec.ForProvider.CIDR != nil {
		t.Errorf("status cidr %q, spec cidr %v: the allocated cidr belongs in the status only", cr.Status.AtProvider.CIDR, cr.Spec.ForProvider.CIDR)
	}
	if n := mr.Deref(cr.Spec.ForProvider.Name); n != "prod" {
		t.Errorf("the server's default name was not late-initialized: %q", n)
	}
	if body := firstPost(f).Body; body["prefix_length"] != 16.0 || body["cidr"] != nil {
		t.Errorf("create body = %v", body)
	}
}

func TestCreateWaitsForReference(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &blockExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Block{Spec: v1alpha1.BlockSpec{ForProvider: v1alpha1.BlockParameters{Name: ptr("main"), CIDR: ptr("10.0.0.0/8")}}}
	if _, err := e.Create(context.Background(), cr); err == nil {
		t.Error("created a block without orgId")
	}
}

func TestDeleteRecursive(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	org := f.Put("org", map[string]any{"name": "acme"})
	block := f.Put("block", map[string]any{"org_id": org, "name": "main"})
	f.Put("stage", map[string]any{"block_id": block, "name": "prod"})
	e := &blockExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Block{}
	meta.SetExternalName(cr, block)
	if _, err := e.Observe(context.Background(), cr); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Delete(context.Background(), cr); !cloudipam.IsConflict(err) {
		t.Fatalf("delete with children: %v, want a 409", err)
	}
	cr.Spec.ForProvider.RecursiveDelete = mrtest.Ptr(true)
	if _, err := e.Delete(context.Background(), cr); err != nil {
		t.Fatal(err)
	}
	if len(f.Objects["stage"]) != 0 || len(f.Objects["block"]) != 0 {
		t.Error("the subtree was not deleted")
	}
}

func TestStaleRevision(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	id := f.Put("org", map[string]any{"name": "acme", "hyperscaler": "aws"})
	e := &orgExternal{c: mrtest.Client(t, f)}
	cr := newOrg("acme")
	meta.SetExternalName(cr, id)
	cr.Spec.ForProvider.DisplayName = ptr("new")
	if _, err := e.Observe(context.Background(), cr); err != nil {
		t.Fatal(err)
	}
	f.Mu.Lock()
	f.Objects["org"][id]["revision"] = 5.0 // someone else changed it
	f.Mu.Unlock()
	if _, err := e.Update(context.Background(), cr); !errors.Is(err, cloudipam.ErrStale) {
		t.Fatalf("err = %v, want ErrStale", err)
	}
}

func TestSubnetworkClearsRegion(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	id := f.Put("subnetwork", map[string]any{"stage_id": "s", "name": "app", "subnet_type": "internal", "cidr": "10.0.0.0/24", "region": "eu-1"})
	e := &subnetworkExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Subnetwork{Spec: v1alpha1.SubnetworkSpec{ForProvider: v1alpha1.SubnetworkParameters{Region: ptr("")}}}
	meta.SetExternalName(cr, id)
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Fatalf("updates = %d", r.Updates)
	}
	if v, ok := f.Get("subnetwork", id)["region"]; !ok || v != nil {
		t.Errorf("region = %v, want null", v)
	}
}

func TestSecondaryRange(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	sn := f.Put("subnetwork", map[string]any{"stage_id": "s", "name": "app"})
	e := &secondaryRangeExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.SecondaryRange{Spec: v1alpha1.SecondaryRangeSpec{ForProvider: v1alpha1.SecondaryRangeParameters{
		SubnetworkID: ptr(sn), Name: ptr("pods"), Kind: ptr("pods"), CIDR: ptr("100.64.0.0/16")}}}
	if r := mrtest.Converge(t, e, cr); r.Creates != 1 {
		t.Fatalf("%+v", r)
	}
	// After an interrupted create (external name lost) the range is found again by name.
	id := meta.GetExternalName(cr)
	meta.SetExternalName(cr, "")
	if r := mrtest.Converge(t, e, cr); r.Creates != 0 || meta.GetExternalName(cr) != id {
		t.Errorf("not recovered: %+v", r)
	}
}

func firstPost(f *fakeipam.Server) fakeipam.Request {
	for _, r := range f.Requests {
		if r.Method == "POST" {
			return r
		}
	}
	return fakeipam.Request{}
}
