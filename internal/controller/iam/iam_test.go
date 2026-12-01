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

package iam

import (
	"context"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/google/go-cmp/cmp"

	v1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/iam/v1alpha1"
	"github.com/Nevana/provider-cloud-ipam/internal/clients/cloudipam/fakeipam"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/mr/mrtest"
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
	r := mrtest.Converge(t, e, cr) // adopted by name, then members patched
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
	o := f.Get("identity_provider", "sso")
	if o["kind"] != "oidc" || o["tenant_id"] != nil {
		t.Errorf("server object = %v", o)
	}
	cr.Spec.ForProvider.Enabled = mrtest.Ptr(false)
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Errorf("%+v", r)
	}
}
