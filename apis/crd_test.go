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

package apis_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"

	iamv1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	ipamv1alpha1 "github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1"
)

// TestCRDValidation installs the CRDs into a real API server and checks the
// CEL rules. It needs the envtest binaries: run `make test`, which sets
// KUBEBUILDER_ASSETS.
func TestCRDValidation(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set; run make test")
	}
	env := &envtest.Environment{CRDDirectoryPaths: []string{filepath.Join("..", "package", "crds")}, ErrorIfCRDPathMissing: true}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = env.Stop() }()
	if err := iamv1alpha1.SchemeBuilder.AddToScheme(scheme.Scheme); err != nil {
		t.Fatal(err)
	}
	if err := ipamv1alpha1.SchemeBuilder.AddToScheme(scheme.Scheme); err != nil {
		t.Fatal(err)
	}
	kube, err := client.New(cfg, client.Options{Scheme: scheme.Scheme})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := kube.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "team-a"}}); err != nil {
		t.Fatal(err)
	}

	obj := func(apiVersion, kind, name string, spec map[string]any) *unstructured.Unstructured {
		u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind, "spec": spec}}
		u.SetName(name)
		if kind != "ClusterProviderConfig" {
			u.SetNamespace("team-a")
		}
		return u
	}
	const ipam = "ipam.cloudipam.dev/v1alpha1"
	const pcv = "cloudipam.dev/v1alpha1"
	secretCreds := map[string]any{"source": "Secret", "secretRef": map[string]any{"namespace": "team-a", "name": "s", "key": "token"}}
	const iam = "iam.cloudipam.dev/v1alpha1"
	secretRef := map[string]any{"name": "s"}
	idp := func(kind string, more map[string]any) map[string]any {
		p := map[string]any{"kind": kind, "displayName": kind, "clientId": "c", "clientSecretEnv": "IPAM_OIDC_SECRET"}
		maps.Copy(p, more)
		return map[string]any{"forProvider": p}
	}
	hook := func(name string, p map[string]any) *unstructured.Unstructured {
		return obj("admin.cloudipam.dev/v1alpha1", "Webhook", name, map[string]any{"forProvider": p})
	}
	grant := func(p map[string]any) map[string]any {
		p["role"] = "roles/ipam.viewer"
		return map[string]any{"forProvider": p}
	}
	envCreds := map[string]any{"source": "Environment", "env": map[string]any{"name": "IPAM_TOKEN"}}

	cases := []struct {
		name    string
		obj     *unstructured.Unstructured
		wantErr string // substring; empty means accepted
	}{
		{"block needs orgId", obj(ipam, "Block", "b1", map[string]any{"forProvider": map[string]any{"name": "main", "cidr": "10.0.0.0/8"}}),
			"spec.forProvider.orgId is a required parameter"},
		{"block with orgIdRef", obj(ipam, "Block", "b2", map[string]any{"forProvider": map[string]any{"name": "main", "cidr": "10.0.0.0/8",
			"orgIdRef": map[string]any{"name": "acme"}}}), ""},
		{"observe only needs no parameters", obj(ipam, "Block", "b3", map[string]any{"managementPolicies": []any{"Observe"},
			"forProvider": map[string]any{}}), ""},
		{"cidr and prefixLength", obj(ipam, "Stage", "s1", map[string]any{"forProvider": map[string]any{"blockId": "x", "stageType": "prod",
			"cidr": "10.0.0.0/16", "prefixLength": 16}}), "mutually exclusive"},
		{"bad slug", obj(ipam, "Subnetwork", "n1", map[string]any{"forProvider": map[string]any{"stageId": "x", "subnetType": "internal",
			"name": "Not_A_Slug"}}), "spec.forProvider.name"},
		{"secondary range kind enum", obj(ipam, "SecondaryRange", "r1", map[string]any{"forProvider": map[string]any{"subnetworkId": "x",
			"name": "a", "kind": "other", "cidr": "10.0.0.0/24"}}), "Unsupported value"},
		{"namespaced config from env", obj(pcv, "ProviderConfig", "p1", map[string]any{"url": "https://ipam", "credentials": envCreds}),
			"must read its token from a Secret"},
		{"namespaced config from secret", obj(pcv, "ProviderConfig", "p2", map[string]any{"url": "https://ipam", "credentials": secretCreds}), ""},
		{"cluster config from env", obj(pcv, "ClusterProviderConfig", "c1", map[string]any{"url": "https://ipam", "credentials": envCreds}), ""},
		{"insecure and CA", obj(pcv, "ClusterProviderConfig", "c2", map[string]any{"url": "https://ipam", "credentials": envCreds,
			"tls": map[string]any{"insecureSkipVerify": true, "caCertSecretRef": map[string]any{"namespace": "a", "name": "b", "key": "c"}}}),
			"cannot be combined"},
		{"url scheme", obj(pcv, "ClusterProviderConfig", "c3", map[string]any{"url": "ipam.example.com", "credentials": envCreds}), "spec.url"},
		{"token fields", obj(iam, "ServiceAccountToken", "t1", map[string]any{"forProvider": map[string]any{
			"serviceAccountId": "x", "name": "ci", "expiresInDays": 30, "renewBeforeDays": 29}, "writeConnectionSecretToRef": secretRef}), ""},
		{"token without connection secret", obj(iam, "ServiceAccountToken", "t2", map[string]any{"forProvider": map[string]any{
			"serviceAccountId": "x", "name": "ci"}}), "spec.writeConnectionSecretToRef is required"},
		{"observed token", obj(iam, "ServiceAccountToken", "t3", map[string]any{"managementPolicies": []any{"Observe"},
			"forProvider": map[string]any{"serviceAccountId": "x"}}), ""},
		{"token renewed at once", obj(iam, "ServiceAccountToken", "t4", map[string]any{"forProvider": map[string]any{
			"serviceAccountId": "x", "name": "ci", "renewBeforeDays": 90}, "writeConnectionSecretToRef": secretRef}), "renewBeforeDays must be smaller"},
		{"okta without issuer", obj(iam, "IdentityProvider", "okta", idp("okta", nil)), "issuer is required"},
		{"okta", obj(iam, "IdentityProvider", "okta", idp("okta", map[string]any{"issuer": "https://x.okta.com"})), ""},
		{"entra without tenant", obj(iam, "IdentityProvider", "entra", idp("entra", nil)), "tenantId is required"},
		{"gitlab", obj(iam, "IdentityProvider", "gitlab", idp("gitlab", nil)), ""},
		{"observed keycloak", obj(iam, "IdentityProvider", "keycloak", map[string]any{"managementPolicies": []any{"Observe"},
			"forProvider": map[string]any{"kind": "keycloak"}}), ""},
		{"grant", obj(iam, "IAMMember", "g1", grant(map[string]any{"stageId": "x", "groupIdRef": map[string]any{"name": "g"}})), ""},
		{"grant on root", obj(iam, "IAMMember", "g2", grant(map[string]any{"root": true, "userId": "u"})), ""},
		{"grant on two nodes", obj(iam, "IAMMember", "g3", grant(map[string]any{"stageId": "x", "orgIdRef": map[string]any{"name": "o"}, "userId": "u"})),
			"set exactly one of root"},
		{"grant on nothing", obj(iam, "IAMMember", "g4", grant(map[string]any{"userId": "u"})), "set exactly one of root"},
		{"grant to nobody", obj(iam, "IAMMember", "g5", grant(map[string]any{"stageId": "x"})), "set exactly one of serviceAccountId"},
		{"grant to two members", obj(iam, "IAMMember", "g6", grant(map[string]any{"stageId": "x", "userId": "u", "groupId": "g"})),
			"set exactly one of serviceAccountId"},
		{"settings threshold", obj("admin.cloudipam.dev/v1alpha1", "Settings", "default", map[string]any{"forProvider": map[string]any{
			"utilizationWarningThreshold": "80%"}}), "utilizationWarningThreshold"},
		{"empty elastic index", obj("admin.cloudipam.dev/v1alpha1", "Settings", "index", map[string]any{"forProvider": map[string]any{
			"elasticIndex": ""}}), "elasticIndex"},
		{"cleared settings", obj("admin.cloudipam.dev/v1alpha1", "Settings", "cleared", map[string]any{"forProvider": map[string]any{
			"alertmanagerUrl": "", "dashboardDefaultLayout": []any{}}}), ""},
		{"webhook without url", hook("w1", map[string]any{"kind": "slack"}), "urlEnv is required"},
		{"unsigned webhook", hook("w2", map[string]any{"kind": "json", "urlEnv": "IPAM_WEBHOOK_A"}), "secretEnv is required"},
		{"webhook with the url itself", hook("w3", map[string]any{"kind": "slack", "urlEnv": "https://hooks.example.com"}), "urlEnv"},
		{"webhook with an unknown event", hook("w4", map[string]any{"kind": "slack", "urlEnv": "IPAM_WEBHOOK_A", "events": []any{"x"}}), "Unsupported value"},
		{"webhook with recipients", hook("w5", map[string]any{"kind": "teams", "urlEnv": "IPAM_WEBHOOK_A", "recipients": []any{"a@example.com"}}),
			"only the kind email"},
		{"email without recipients", hook("w6", map[string]any{"kind": "email"}), "recipients is required"},
		{"email with url", hook("w7", map[string]any{"kind": "email", "recipients": []any{"a@example.com"}, "urlEnv": "IPAM_WEBHOOK_A"}),
			"recipients instead of urlEnv"},
		{"slack without secret", hook("w8", map[string]any{"kind": "slack", "urlEnv": "IPAM_WEBHOOK_A", "secretEnv": ""}), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := kube.Create(ctx, tc.obj)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("rejected: %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}

	t.Run("examples", func(t *testing.T) {
		for _, n := range []string{"platform", "crossplane-system"} {
			if err := kube.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: n}}); err != nil {
				t.Fatal(err)
			}
		}
		files, _ := filepath.Glob(filepath.Join("..", "examples", "*", "*.yaml"))
		if len(files) < 15 {
			t.Fatalf("found %d examples", len(files))
		}
		for _, file := range files {
			if strings.Contains(file, string(filepath.Separator)+"composition"+string(filepath.Separator)) {
				continue // needs the Crossplane CRDs
			}
			data, err := os.ReadFile(file) //nolint:gosec // test input
			if err != nil {
				t.Fatal(err)
			}
			for i, doc := range strings.Split(string(data), "\n---\n") {
				u := &unstructured.Unstructured{}
				if err := yaml.Unmarshal([]byte(doc), &u.Object); err != nil {
					t.Fatalf("%s #%d: %v", file, i, err)
				}
				if err := kube.Create(ctx, u, client.DryRunAll); err != nil {
					t.Errorf("%s #%d (%s): %v", file, i, u.GetKind(), err)
				}
			}
		}
	})

	t.Run("immutable fields", func(t *testing.T) {
		s := obj(ipam, "Stage", "s2", map[string]any{"forProvider": map[string]any{"blockId": "x", "stageType": "prod", "prefixLength": 16}})
		if err := kube.Create(ctx, s); err != nil {
			t.Fatal(err)
		}
		_ = unstructured.SetNestedField(s.Object, int64(20), "spec", "forProvider", "prefixLength")
		if err := kube.Update(ctx, s); err == nil || !strings.Contains(err.Error(), "prefixLength is immutable") {
			t.Errorf("prefixLength changed: %v", err)
		}
		_ = unstructured.SetNestedField(s.Object, int64(16), "spec", "forProvider", "prefixLength")
		_ = unstructured.SetNestedField(s.Object, "y", "spec", "forProvider", "blockId")
		if err := kube.Update(ctx, s); err == nil || !strings.Contains(err.Error(), "blockId is immutable") {
			t.Errorf("blockId changed: %v", err)
		}
	})

	t.Run("empty lists", func(t *testing.T) { // they mean "remove all", so a write must keep them
		g := &iamv1alpha1.Group{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "empty"}}
		n := "empty"
		g.Spec.ForProvider = iamv1alpha1.GroupParameters{Name: &n, Members: []string{}}
		if err := kube.Create(ctx, g); err != nil {
			t.Fatal(err)
		}
		if g.Spec.ForProvider.Members == nil || g.Spec.ForProvider.Mappings != nil {
			t.Errorf("spec = %+v", g.Spec.ForProvider)
		}
		o := &ipamv1alpha1.Org{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "empty"}}
		o.Spec.ForProvider = ipamv1alpha1.OrgParameters{Name: &n, Hyperscaler: &n, Labels: map[string]string{}}
		if err := kube.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
		if o.Spec.ForProvider.Labels == nil {
			t.Error("empty labels got lost")
		}
	})

	t.Run("default provider config", func(t *testing.T) {
		got := &unstructured.Unstructured{}
		got.SetAPIVersion(ipam)
		got.SetKind("Block")
		if err := kube.Get(ctx, client.ObjectKey{Namespace: "team-a", Name: "b2"}, got); err != nil {
			t.Fatal(err)
		}
		ref, _, _ := unstructured.NestedStringMap(got.Object, "spec", "providerConfigRef")
		if ref["kind"] != "ClusterProviderConfig" || ref["name"] != "default" {
			t.Errorf("providerConfigRef = %v", ref)
		}
	})
}
