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

package iam

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/google/go-cmp/cmp"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam/fakeipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr/mrtest"
)

func TestRole(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &roleExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Role{Spec: v1alpha1.RoleSpec{ForProvider: v1alpha1.RoleParameters{
		Title: mrtest.Ptr("Allocator"), Permissions: []string{"ipam.subnetworks.create", "ipam.subnetworks.get"}}}}
	meta.SetExternalName(cr, "allocator")
	mrtest.Converge(t, e, cr)
	if cr.Status.AtProvider.ID != "roles/custom.allocator" {
		t.Fatalf("id = %q", cr.Status.AtProvider.ID)
	}
	// Order does not matter.
	cr.Spec.ForProvider.Permissions = []string{"ipam.subnetworks.get", "ipam.subnetworks.create"}
	if r := mrtest.Converge(t, e, cr); r.Updates != 0 {
		t.Errorf("reordered permissions caused an update")
	}
	cr.Spec.ForProvider.Permissions = []string{"ipam.subnetworks.get"}
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Errorf("%+v", r)
	}
	if _, err := e.Delete(context.Background(), cr); err != nil || f.Get("role", "roles/custom.allocator") != nil {
		t.Errorf("delete: %v", err)
	}
}

func TestGroupKeepsSyncedMembers(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	id := f.Put("group", map[string]any{"name": "netops", "display_name": "", "description": "", "members": []any{
		map[string]any{"user_id": "u-synced", "source": "entra"}, map[string]any{"user_id": "u1", "source": "manual"}}})
	e := &groupExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Group{Spec: v1alpha1.GroupSpec{ForProvider: v1alpha1.GroupParameters{Name: mrtest.Ptr("netops"), Members: []string{"u2", "u1"}}}}
	meta.SetExternalName(cr, id)
	r := mrtest.Converge(t, e, cr)
	if r.Creates != 0 || r.Updates != 1 || meta.GetExternalName(cr) != id {
		t.Fatalf("%+v", r)
	}
	if !cmp.Equal(cr.Status.AtProvider.Members, []string{"u1", "u2"}) {
		t.Errorf("members = %v", cr.Status.AtProvider.Members)
	}
	if ms := f.Get("group", id)["members"].([]any); len(ms) != 3 {
		t.Errorf("synced member lost: %v", ms)
	}
}

func TestGroupMappings(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &groupExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.Group{Spec: v1alpha1.GroupSpec{ForProvider: v1alpha1.GroupParameters{Name: mrtest.Ptr("netops")}}}
	a, b := v1alpha1.GroupMapping{Provider: mrtest.Ptr("entra"), ExternalGroup: "g1"}, v1alpha1.GroupMapping{Provider: mrtest.Ptr("google"), ExternalGroup: "g2"}
	cr.Spec.ForProvider.Mappings = []v1alpha1.GroupMapping{a, b}
	mrtest.Converge(t, e, cr)
	id := meta.GetExternalName(cr)
	want := []any{map[string]any{"provider": "entra", "external_group": "g1"}, map[string]any{"provider": "google", "external_group": "g2"}}
	if d := cmp.Diff(want, f.Get("group", id)["mappings"]); d != "" {
		t.Error(d)
	}
	for _, step := range []struct {
		name     string
		mappings []v1alpha1.GroupMapping
		updates  int
		left     int
	}{{"other order", []v1alpha1.GroupMapping{b, a}, 0, 2}, {"one removed", []v1alpha1.GroupMapping{b}, 1, 1}, {"not managed", nil, 0, 1},
		{"all removed", []v1alpha1.GroupMapping{}, 1, 0}} {
		cr.Spec.ForProvider.Mappings = step.mappings
		if r := mrtest.Converge(t, e, cr); r.Updates != step.updates || len(f.Get("group", id)["mappings"].([]any)) != step.left {
			t.Errorf("%s: %+v, server %v", step.name, r, f.Get("group", id)["mappings"])
		}
	}
	// The empty list survives a write of the managed resource.
	data, err := json.Marshal(cr.Spec.ForProvider)
	if err != nil || !strings.Contains(string(data), `"mappings":[]`) || strings.Contains(string(data), "members") {
		t.Errorf("spec = %s, %v", data, err)
	}
}

func TestServiceAccountAndToken(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	c := mrtest.Client(t, f)
	sa := &v1alpha1.ServiceAccount{Spec: v1alpha1.ServiceAccountSpec{ForProvider: v1alpha1.ServiceAccountParameters{
		Name: mrtest.Ptr("sa-ci"), Disabled: mrtest.Ptr(true)}}}
	if r := mrtest.Converge(t, &saExternal{c: c}, sa); r.Creates != 1 || r.Updates != 1 {
		t.Fatalf("created disabled in two steps expected: %+v", r)
	}
	if !sa.Status.AtProvider.Disabled {
		t.Error("not disabled")
	}

	te := &tokenExternal{c: c}
	tok := &v1alpha1.ServiceAccountToken{Spec: v1alpha1.ServiceAccountTokenSpec{ForProvider: v1alpha1.ServiceAccountTokenParameters{
		ServiceAccountID: mrtest.Ptr(meta.GetExternalName(sa)), Name: mrtest.Ptr("ci"), ExpiresInDays: mrtest.Ptr[int64](30)}}}
	r := mrtest.Converge(t, te, tok)
	secret := string(r.Connection[ConnTokenKey])
	if r.Creates != 1 || secret == "" || string(r.Connection[ConnURLKey]) != f.URL {
		t.Fatalf("connection details = %v", r.Connection)
	}
	if tok.Status.AtProvider.ExpiresAt == "" {
		t.Error("expiresAt missing")
	}

	// A revoked token is created again, with a new secret.
	f.Mu.Lock()
	delete(f.Objects["token"], meta.GetExternalName(tok))
	f.Mu.Unlock()
	r = mrtest.Converge(t, te, tok)
	if r.Creates != 1 || string(r.Connection[ConnTokenKey]) == secret {
		t.Errorf("not rotated: %+v", r)
	}
	if _, err := te.Delete(context.Background(), tok); err != nil || len(f.Objects["token"]) != 0 {
		t.Errorf("revoke: %v", err)
	}
}

func TestIdentityProvider(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &idpExternal{c: mrtest.Client(t, f)}
	cr := &v1alpha1.IdentityProvider{Spec: v1alpha1.IdentityProviderSpec{ForProvider: v1alpha1.IdentityProviderParameters{
		Kind: mrtest.Ptr("oidc"), DisplayName: mrtest.Ptr("SSO"), Issuer: mrtest.Ptr("https://sso.example.com"),
		ClientID: mrtest.Ptr("ipam"), ClientSecretEnv: mrtest.Ptr("IPAM_OIDC_SSO_SECRET"), AllowedDomains: []string{"example.com"}}}}
	meta.SetExternalName(cr, "sso")
	mrtest.Converge(t, e, cr)
	cr.Spec.ForProvider.AllowedDomains = []string{"Example.COM"}
	if r := mrtest.Converge(t, e, cr); r.Updates != 0 {
		t.Error("an upper-case domain caused an update")
	}
	o := f.Get("identity_provider", "sso")
	if o["kind"] != "oidc" || o["tenant_id"] != nil {
		t.Errorf("server object = %v", o)
	}
	cr.Spec.ForProvider.Enabled = mrtest.Ptr(false)
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Errorf("%+v", r)
	}
}
