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

package mr

import (
	"context"
	"strings"
	"testing"
	"time"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/Nevana/provider-cloud-ipam/apis"
	apisv1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/v1alpha1"
)

func secret(ns, name, value string) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}, Data: map[string][]byte{"token": []byte(value)}}
}

func spec(secretNS string) apisv1alpha1.ProviderConfigSpec {
	return apisv1alpha1.ProviderConfigSpec{URL: "https://ipam.example.com",
		Credentials: apisv1alpha1.ProviderCredentials{Source: xpv2.CredentialsSourceSecret, CommonCredentialSelectors: xpv2.CommonCredentialSelectors{
			SecretRef: &xpv2.SecretKeySelector{SecretReference: xpv2.SecretReference{Namespace: secretNS, Name: "ipam"}, Key: "token"}}},
		RequestTimeout: &metav1.Duration{Duration: 5 * time.Second}, MaxRetries: new(int64)}
}

func TestResolveConfig(t *testing.T) {
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	_ = apis.AddToScheme(s)
	kube := fake.NewClientBuilder().WithScheme(s).WithObjects(
		secret("team-a", "ipam", "ipam_t_a\n"),
		secret("crossplane-system", "ipam", "ipam_t_admin"),
		&apisv1alpha1.ProviderConfig{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "default"}, Spec: spec("crossplane-system")},
		&apisv1alpha1.ClusterProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: "default"}, Spec: spec("crossplane-system")},
	).Build()
	ctx := context.Background()

	// A namespaced ProviderConfig reads the Secret of its own namespace, whatever its secretRef says.
	cfg, err := ResolveConfig(ctx, kube, "team-a", &xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "default"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "ipam_t_a" || cfg.Timeout != 5*time.Second || cfg.MaxRetries != 0 {
		t.Errorf("cfg = %+v", cfg)
	}

	cfg, err = ResolveConfig(ctx, kube, "team-a", &xpv2.ProviderConfigReference{Kind: "ClusterProviderConfig", Name: "default"})
	if err != nil || cfg.Token != "ipam_t_admin" {
		t.Errorf("cluster config: %+v, %v", cfg, err)
	}

	if _, err := ResolveConfig(ctx, kube, "team-b", &xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "default"}); err == nil {
		t.Error("a ProviderConfig of another namespace was used")
	}
	if _, err := ResolveConfig(ctx, kube, "team-a", &xpv2.ProviderConfigReference{Kind: "Other", Name: "x"}); err == nil ||
		!strings.Contains(err.Error(), "unsupported") {
		t.Errorf("unknown kind: %v", err)
	}
}

func TestDiff(t *testing.T) {
	d := NewDiff()
	d.Str("a", "a", nil, "x")                                    // unmanaged
	d.Str("b", "b", ptr("x"), "x")                               // equal
	d.Map("c", "c", map[string]string{}, nil)                    // both empty
	d.Set("d", "d", []string{"y", "x", "x"}, []string{"x", "y"}) // same set
	if !d.UpToDate() {
		t.Fatalf("diff = %s", d)
	}
	d.Bool("e", "e", ptr(true), false)
	d.Map("f", "f", map[string]string{}, map[string]string{"k": "v"})
	if d.UpToDate() || len(d.Body) != 2 || !strings.Contains(d.String(), "e, f") {
		t.Errorf("diff = %s %v", d, d.Body)
	}
}

func ptr[T any](v T) *T { return &v }
