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

package catalog

import (
	"context"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"

	v1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/catalog/v1alpha1"
	"github.com/Nevana/provider-cloud-ipam/internal/clients/cloudipam/fakeipam"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/mr/mrtest"
)

func TestHyperscaler(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &hyperscalerExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Hyperscaler{Spec: v1alpha1.HyperscalerSpec{ForProvider: v1alpha1.HyperscalerParameters{
		DisplayName: mrtest.Ptr("Amazon Web Services"), ReservedIPsPerSubnet: mrtest.Ptr[int64](5)}}}
	meta.SetExternalName(cr, "aws") // what the NameAsExternalName initializer does with metadata.name
	if r := mrtest.Converge(t, e, cr); r.Creates != 1 {
		t.Fatalf("%+v", r)
	}
	if o := f.Get("hyperscaler", "aws"); o["slug"] != "aws" || o["reserved_ips_per_subnet"] != 5.0 {
		t.Errorf("server object = %v", o)
	}
	cr.Spec.ForProvider.Enabled = mrtest.Ptr(false)
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Errorf("%+v", r)
	}
	if _, err := e.Delete(context.Background(), cr); err != nil {
		t.Fatal(err)
	}
	if f.Get("hyperscaler", "aws") != nil {
		t.Error("not deleted")
	}
}

func TestStageAndSubnetTypes(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	c := mrtest.Client(t, f)
	st := &v1alpha1.StageType{Spec: v1alpha1.StageTypeSpec{ForProvider: v1alpha1.StageTypeParameters{
		CatalogEntryParameters: v1alpha1.CatalogEntryParameters{DisplayName: mrtest.Ptr("Production"), SortOrder: mrtest.Ptr[int64](10)}}}}
	meta.SetExternalName(st, "prod")
	mrtest.Converge(t, &entryExternal[*v1alpha1.StageType]{c: c, path: "/v1/stage-types", what: "stage type", fields: stageTypeFields}, st)
	if f.Get("stage_type", "prod") == nil || st.Status.AtProvider.Slug != "prod" {
		t.Errorf("stage type not created: %+v", st.Status.AtProvider)
	}

	// An existing subnet type is observed, not created again.
	f.Put("subnet_type", map[string]any{"slug": "internal", "display_name": "Internal", "sort_order": 100.0})
	sn := &v1alpha1.SubnetType{}
	meta.SetExternalName(sn, "internal")
	r := mrtest.Converge(t, &entryExternal[*v1alpha1.SubnetType]{c: c, path: "/v1/subnet-types", what: "subnet type", fields: subnetTypeFields}, sn)
	if r.Creates != 0 || mrtest.Deref(sn.Spec.ForProvider.SortOrder) != 100 {
		t.Errorf("%+v, sortOrder %v", r, sn.Spec.ForProvider.SortOrder)
	}
}
