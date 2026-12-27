//go:build e2e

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

package e2e

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	ipamv1alpha1 "github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1"
	apisv1alpha1 "github.com/Nevana/provider-cloudipam/apis/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
)

// checkOwner runs the provider with the token of a service account that owns
// one org. The server answers it with a 403 for a missing object.
func checkOwner(ctx context.Context, t *testing.T, kube client.Client, admin *cloudipam.Client, url, suffix string) {
	t.Helper()
	type object struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	post := func(path string, body map[string]any) object {
		t.Helper()
		o, err := cloudipam.Send[object](ctx, admin, http.MethodPost, path, body, 0)
		if err != nil {
			t.Fatal(err)
		}
		return *o
	}
	org := post("/v1/orgs", map[string]any{"name": "owner-" + suffix, "hyperscaler": "aws"})
	sa := post("/v1/iam/service-accounts", map[string]any{"name": "sa-owner-" + suffix})
	token := post(cloudipam.Path("/v1/iam/service-accounts/%s/tokens", sa.ID), map[string]any{"name": "e2e"})
	defer func() {
		_ = admin.Do(ctx, http.MethodDelete, cloudipam.Path("/v1/iam/service-accounts/%s", sa.ID), nil, 0, nil)
		_ = admin.Do(ctx, http.MethodDelete, cloudipam.Path("/v1/orgs/%s", org.ID)+"?recursive=true", nil, 0, nil)
	}()
	setOwners := func(members ...map[string]any) {
		t.Helper()
		bindings := []map[string]any{}
		if len(members) > 0 {
			bindings = append(bindings, map[string]any{"role": "roles/ipam.owner", "members": members})
		}
		if err := admin.Do(ctx, http.MethodPut, "/v1/iam/policy", map[string]any{
			"resource": map[string]any{"kind": "org", "id": org.ID}, "bindings": bindings}, 0, nil); err != nil {
			t.Fatal(err)
		}
	}
	setOwners(map[string]any{"type": "serviceAccount", "id": sa.ID})
	taken := post(cloudipam.Path("/v1/orgs/%s/blocks", org.ID), map[string]any{"name": "taken", "cidr": "192.168.0.0/16", "deletion_protection": false})

	create := func(o client.Object) {
		t.Helper()
		if err := kube.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	create(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "owner"}, StringData: map[string]string{"token": token.Token}})
	create(&apisv1alpha1.ProviderConfig{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "owner"}, Spec: apisv1alpha1.ProviderConfigSpec{
		URL: url, Credentials: apisv1alpha1.ProviderCredentials{Source: xpv2.CredentialsSourceSecret, CommonCredentialSelectors: xpv2.CommonCredentialSelectors{
			SecretRef: &xpv2.SecretKeySelector{SecretReference: xpv2.SecretReference{Namespace: ns, Name: "owner"}, Key: "token"}}}}})
	newBlock := func(name, cidr string) *ipamv1alpha1.Block {
		return &ipamv1alpha1.Block{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "owner-" + name}, Spec: ipamv1alpha1.BlockSpec{
			ManagedResourceSpec: xpv2.ManagedResourceSpec{ProviderConfigReference: &xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "owner"}},
			ForProvider:         ipamv1alpha1.BlockParameters{OrgID: ptr(org.ID), Name: ptr(name), CIDR: ptr(cidr), DeletionProtection: ptr(false)}}}
	}
	block, other := newBlock("main", "10.0.0.0/8"), newBlock("taken", "172.16.0.0/12")
	create(block)
	create(other)
	waitReady(ctx, t, kube, block)
	message := func(o client.Object) string {
		_ = kube.Get(ctx, client.ObjectKeyFromObject(o), o)
		c := o.(conditioned).GetCondition(xpv2.TypeSynced)
		if c.Status == corev1.ConditionTrue {
			return ""
		}
		return c.Message
	}
	remove := func(o client.Object) {
		t.Helper()
		if err := kube.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(ctx, t, fmt.Sprintf("%s gone", o.GetName()), func() bool {
			return apierrors.IsNotFound(kube.Get(ctx, client.ObjectKeyFromObject(o), o))
		})
	}

	// A block of that name exists: it is neither changed nor deleted.
	eventually(ctx, t, "the error names the existing block", func() bool { return strings.Contains(message(other), taken.ID) })
	remove(other)
	if b, err := cloudipam.Get[cloudipam.Block](ctx, admin, cloudipam.Path("/v1/blocks/%s", taken.ID)); err != nil || b.Revision != 1 {
		t.Errorf("the existing block was touched: %+v, %v", b, err)
	}

	// Without access nothing happens, with access a deleted block is created again.
	first := meta.GetExternalName(block)
	setOwners()
	eventually(ctx, t, "the lost access is reported", func() bool { return strings.Contains(message(block), "403") })
	if id := meta.GetExternalName(block); id != first {
		t.Errorf("external name changed to %s", id)
	}
	setOwners(map[string]any{"type": "serviceAccount", "id": sa.ID})
	drop := func(id string) {
		t.Helper()
		if err := admin.Do(ctx, http.MethodDelete, cloudipam.Path("/v1/blocks/%s", id), nil, 0, nil); err != nil {
			t.Fatal(err)
		}
	}
	drop(first)
	eventually(ctx, t, "the block is created again", func() bool {
		return message(block) == "" && meta.GetExternalName(block) != first
	})
	drop(meta.GetExternalName(block))
	remove(block)
}
