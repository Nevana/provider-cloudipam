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

package ipam

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam/fakeipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr/mrtest"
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

func TestExistingOrg(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	id := f.Put("org", map[string]any{"name": "acme", "hyperscaler": "aws", "display_name": "ACME", "description": "", "labels": map[string]any{}})
	f.Put("org", map[string]any{"name": "acme-two", "hyperscaler": "aws"})
	e := &orgExternal{c: mrtest.Client(t, f)}
	ctx := context.Background()

	// An org made by someone else is not taken over; the error names it.
	if _, err := e.Observe(ctx, newOrg("acme")); err == nil || !strings.Contains(err.Error(), "crossplane.io/external-name: "+id) {
		t.Errorf("err = %v, want the id %s", err, id)
	}
	// Deleting that managed resource leaves the org alone.
	cr := newOrg("acme")
	cr.DeletionTimestamp = &metav1.Time{Time: time.Now()}
	if obs, err := e.Observe(ctx, cr); err != nil || obs.ResourceExists {
		t.Errorf("being deleted: %+v, %v; want no object", obs, err)
	}

	for name, prepare := range map[string]func(*v1alpha1.Org){
		"external name":      func(cr *v1alpha1.Org) { meta.SetExternalName(cr, id) },
		"interrupted create": func(cr *v1alpha1.Org) { meta.SetExternalCreatePending(cr, time.Now()) },
		"unconfirmed create": func(cr *v1alpha1.Org) { meta.AddAnnotations(cr, map[string]string{mr.AnnotationUnconfirmed: "x"}) },
		"observe only": func(cr *v1alpha1.Org) {
			cr.Spec.ManagementPolicies = xpv2.ManagementPolicies{xpv2.ManagementActionObserve}
		},
	} {
		cr := newOrg("acme")
		prepare(cr)
		obs, err := e.Observe(ctx, cr)
		if err != nil || !obs.ResourceExists || !obs.ResourceLateInitialized || meta.GetExternalName(cr) != id {
			t.Errorf("%s: obs = %+v, external name %q, %v", name, obs, meta.GetExternalName(cr), err)
		}
		if dn := cr.Spec.ForProvider.DisplayName; dn == nil || *dn != "ACME" {
			t.Errorf("%s: displayName not late-initialized: %v", name, dn)
		}
	}
	if f.Count("POST", ".")+f.Count("PATCH", ".")+f.Count("DELETE", ".") != 0 {
		t.Error("the existing org was touched")
	}
}

func TestStageAllocatesWithPrefixLength(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	org := f.Put("org", map[string]any{"name": "acme"})
	block := f.Put("block", map[string]any{"org_id": org, "name": "main", "cidr": "10.0.0.0/8"})
	e := &stageExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Stage{ObjectMeta: metav1.ObjectMeta{Name: "team-prod"}, Spec: v1alpha1.StageSpec{ForProvider: v1alpha1.StageParameters{
		BlockID: ptr(block), StageType: ptr("prod"), PrefixLength: mrtest.Ptr[int64](16)}}}
	mrtest.Converge(t, e, cr)
	if cr.Status.AtProvider.CIDR == "" || cr.Spec.ForProvider.CIDR != nil {
		t.Errorf("status cidr %q, spec cidr %v: the allocated cidr belongs in the status only", cr.Status.AtProvider.CIDR, cr.Spec.ForProvider.CIDR)
	}
	if n := mr.Deref(cr.Spec.ForProvider.Name); n != "team-prod" {
		t.Errorf("name = %q, want metadata.name", n)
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
	meta.SetExternalCreatePending(cr, time.Now())
	if r := mrtest.Converge(t, e, cr); r.Creates != 0 || meta.GetExternalName(cr) != id {
		t.Errorf("not recovered: %+v", r)
	}
}

func TestStageNames(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	block := f.Put("block", map[string]any{"org_id": "o", "name": "main", "cidr": "10.0.0.0/8"})
	stage := f.Put("stage", map[string]any{"block_id": block, "name": "prod-2", "stage_type": "prod", "cidr": "10.0.0.0/16"})
	e := &stageExternal{c: mrtest.Client(t, f)}
	newStage := func(name string) *v1alpha1.Stage {
		return &v1alpha1.Stage{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: v1alpha1.StageSpec{ForProvider: v1alpha1.StageParameters{
			BlockID: ptr(block), StageType: ptr("prod"), PrefixLength: mrtest.Ptr[int64](16)}}}
	}
	// A stage from an earlier release keeps the name that the server gave it.
	old := newStage("web")
	meta.SetExternalName(old, stage)
	if r := mrtest.Converge(t, e, old); r.Updates != 0 || mr.Deref(old.Spec.ForProvider.Name) != "prod-2" {
		t.Errorf("%+v, name %q", r, mr.Deref(old.Spec.ForProvider.Name))
	}
	if _, err := e.Create(context.Background(), newStage("prod.v2")); err == nil || !strings.Contains(err.Error(), "spec.forProvider.name") {
		t.Errorf("err = %v, want a hint to set the name", err)
	}
	if f.Count("POST", ".") != 0 {
		t.Error("a stage was created")
	}
}

// Without super admin rights the server answers 403 for a missing object.
func TestGoneWithoutSuperAdmin(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	f.Permissions = map[string][]string{"block-1": {"ipam.stages.get"}, "stage-1": {"ipam.subnetworks.get"}}
	c := mrtest.Client(t, f)
	ctx := context.Background()

	gone := &v1alpha1.Stage{}
	meta.SetExternalName(gone, "stage-gone")
	gone.Spec.ForProvider.BlockID = ptr("block-1")
	if obs, err := (&stageExternal{c: c}).Observe(ctx, gone); err != nil || obs.ResourceExists {
		t.Errorf("deleted stage: %+v, %v; want no object", obs, err)
	}
	gone.Spec.ForProvider.BlockID = ptr("block-2") // no access to the parent: the stage may still be there
	if _, err := (&stageExternal{c: c}).Observe(ctx, gone); !cloudipam.IsForbidden(err) {
		t.Errorf("lost access: %v, want the 403", err)
	}
	gone.Status.AtProvider.BlockID = "block-1" // the observed parent counts, not the one in the spec
	if obs, err := (&stageExternal{c: c}).Observe(ctx, gone); err != nil || obs.ResourceExists {
		t.Errorf("deleted stage, parent from the status: %+v, %v", obs, err)
	}
	sn := &v1alpha1.Subnetwork{}
	meta.SetExternalName(sn, "subnetwork-gone")
	sn.Spec.ForProvider.StageID = ptr("stage-1")
	if obs, err := (&subnetworkExternal{c: c}).Observe(ctx, sn); err != nil || obs.ResourceExists {
		t.Errorf("deleted subnetwork: %+v, %v; want no object", obs, err)
	}
	org := newOrg("gone") // only a grant on the root tells
	meta.SetExternalName(org, "org-gone")
	if _, err := (&orgExternal{c: c}).Observe(ctx, org); !cloudipam.IsForbidden(err) {
		t.Errorf("org: %v, want the 403", err)
	}
}

func TestChangesThatCannotBeApplied(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	id := f.Put("stage", map[string]any{"block_id": "block-1", "name": "prod", "stage_type": "prod", "cidr": "10.0.0.0/16"})
	e := &stageExternal{c: mrtest.Client(t, f)}
	for want, change := range map[string]func(*v1alpha1.StageParameters){
		"blockId cannot change from block-1 to block-2": func(p *v1alpha1.StageParameters) { p.BlockID = ptr("block-2") },
		"prefixLength is 20 but the range is 10.0.0.0/16": func(p *v1alpha1.StageParameters) {
			p.PrefixLength, p.Description = mrtest.Ptr[int64](20), ptr("changed too")
		},
	} {
		cr := &v1alpha1.Stage{}
		meta.SetExternalName(cr, id)
		change(&cr.Spec.ForProvider)
		obs, err := e.Observe(context.Background(), cr)
		if err != nil || obs.ResourceUpToDate {
			t.Errorf("obs = %+v, %v; want a difference", obs, err)
		}
		if _, err := e.Update(context.Background(), cr); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	if f.Count("PATCH", ".") != 0 {
		t.Error("the stage was changed")
	}
}

func TestCIDRSpellings(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	id := f.Put("block", map[string]any{"org_id": "o", "name": "v6", "cidr": "2001:db8::/32"})
	e := &blockExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Block{}
	meta.SetExternalName(cr, id)
	for _, s := range []string{"2001:DB8::/32", "2001:0db8::/32", "2001:db8:0:0:0:0:0:0/32"} {
		cr.Spec.ForProvider.CIDR = ptr(s)
		if r := mrtest.Converge(t, e, cr); r.Updates != 0 {
			t.Errorf("%s caused an update", s)
		}
	}
	cr.Spec.ForProvider.CIDR = ptr("2001:db8::/31")
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Errorf("a new range was not applied: %+v", r)
	}
}

func TestCapacity(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	id := f.Put("block", map[string]any{"org_id": "o", "name": "main", "cidr": "10.0.0.0/8"})
	e := &blockExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Block{}
	meta.SetExternalName(cr, id)
	mrtest.Converge(t, e, cr)
	if cr.Status.AtProvider.Capacity != nil {
		t.Errorf("capacity = %+v, want none", cr.Status.AtProvider.Capacity)
	}
	f.Mu.Lock()
	f.Objects["block"][id]["capacity"] = map[string]any{"total": "16777216", "allocated": "65536", "available": "16711680",
		"utilization": 0.00390625, "largest_free_prefix": 9}
	f.Mu.Unlock()
	if r := mrtest.Converge(t, e, cr); r.Updates != 0 {
		t.Error("the capacity caused an update")
	}
	want := &v1alpha1.Capacity{Total: "16777216", Allocated: "65536", Available: "16711680", Utilization: "0.0039", LargestFreePrefix: mrtest.Ptr[int64](9)}
	if d := cmp.Diff(want, cr.Status.AtProvider.Capacity); d != "" {
		t.Error(d)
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
