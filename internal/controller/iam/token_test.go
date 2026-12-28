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
	"net/http"
	"testing"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/google/go-cmp/cmp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam/fakeipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr/mrtest"
)

// tokenEnv is a service account with managed tokens. Every step uses a new
// external client, as the reconciler does.
type tokenEnv struct {
	t    *testing.T
	f    *fakeipam.Server
	kube client.Client
	sa   string
}

func newTokenEnv(t *testing.T) *tokenEnv {
	t.Helper()
	f := fakeipam.New()
	t.Cleanup(f.Close)
	return &tokenEnv{t: t, f: f, kube: fake.NewClientBuilder().Build(), sa: f.Put("service_account", map[string]any{"name": "sa-ci"})}
}

func (v *tokenEnv) token() *v1alpha1.ServiceAccountToken {
	return &v1alpha1.ServiceAccountToken{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "ci"}, Spec: v1alpha1.ServiceAccountTokenSpec{
		ManagedResourceSpec: xpv2.ManagedResourceSpec{WriteConnectionSecretToReference: &xpv2.LocalSecretReference{Name: "ci"}},
		ForProvider:         v1alpha1.ServiceAccountTokenParameters{ServiceAccountID: &v.sa, Name: mrtest.Ptr("ci")}}}
}

func (v *tokenEnv) put(created, expires time.Time) string {
	return v.f.Put("token", map[string]any{"service_account_id": v.sa, "name": "ci", "created_at": created.Format(time.RFC3339), "expires_at": expires.Format(time.RFC3339)})
}

func (v *tokenEnv) secret(data map[string][]byte) {
	v.t.Helper()
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "ci"}}
	_ = v.kube.Delete(context.Background(), s)
	if err := v.kube.Create(context.Background(), &corev1.Secret{ObjectMeta: s.ObjectMeta, Data: data}); err != nil {
		v.t.Fatal(err)
	}
}

// reconcile observes and creates when needed, and reports whether it created.
func (v *tokenEnv) reconcile(cr *v1alpha1.ServiceAccountToken) (bool, error) {
	v.t.Helper()
	e := &tokenExternal{c: mrtest.Client(v.t, v.f), secrets: v.kube}
	obs, err := e.Observe(context.Background(), cr)
	if err != nil {
		v.t.Fatal(err)
	}
	if obs.ResourceExists {
		return false, nil
	}
	meta.SetExternalCreatePending(cr, time.Now())
	c, err := e.Create(context.Background(), cr)
	if err != nil {
		meta.SetExternalCreateFailed(cr, time.Now())
		return true, err
	}
	meta.SetExternalCreateSucceeded(cr, time.Now())
	v.secret(c.ConnectionDetails)
	return true, nil
}

func (v *tokenEnv) ids() []string {
	v.f.Mu.Lock()
	defer v.f.Mu.Unlock()
	ids := []string{}
	for id := range v.f.Objects["token"] {
		ids = append(ids, id)
	}
	return ids
}

func TestTokenWithLostSecret(t *testing.T) {
	for name, data := range map[string]map[string][]byte{"no token": {"other": []byte("x")}, "empty token": {"token": nil}} {
		v := newTokenEnv(t)
		cr := v.token()
		old := v.put(time.Now(), time.Now().Add(90*day))
		meta.SetExternalName(cr, old)
		v.secret(data)
		if created, err := v.reconcile(cr); !created || err != nil {
			t.Fatalf("%s: not replaced: %v", name, err)
		}
		if d := cmp.Diff([]string{meta.GetExternalName(cr)}, v.ids()); d != "" || meta.GetExternalName(cr) == old {
			t.Errorf("%s: the old token is not revoked: %s", name, d)
		}
		if created, _ := v.reconcile(cr); created {
			t.Errorf("%s: replaced again", name)
		}
	}

	// Observed only, or being deleted: never replaced.
	v := newTokenEnv(t)
	for name, prepare := range map[string]func(*v1alpha1.ServiceAccountToken){
		"observe only": func(cr *v1alpha1.ServiceAccountToken) {
			cr.Spec.ManagementPolicies = xpv2.ManagementPolicies{xpv2.ManagementActionObserve}
		},
		"being deleted":     func(cr *v1alpha1.ServiceAccountToken) { cr.DeletionTimestamp = &metav1.Time{Time: time.Now()} },
		"without reference": func(cr *v1alpha1.ServiceAccountToken) { cr.Spec.WriteConnectionSecretToReference = nil },
	} {
		cr := v.token()
		meta.SetExternalName(cr, v.put(time.Now(), time.Now().Add(90*day)))
		prepare(cr)
		if created, _ := v.reconcile(cr); created {
			t.Errorf("%s: replaced", name)
		}
	}
	if v.f.Count(http.MethodDelete, ".") != 0 {
		t.Error("a token was revoked")
	}
}

func TestLostAnswerLeavesOneToken(t *testing.T) {
	v := newTokenEnv(t)
	cr := v.token()
	other := v.put(time.Now().Add(-time.Hour), time.Now().Add(day)) // older than the create: not ours
	for range 2 {
		orphan := ""
		v.f.Fail = func(r *http.Request) int {
			if r.Method != http.MethodPost {
				return 0
			}
			return http.StatusBadGateway
		}
		if _, err := v.reconcile(cr); err == nil {
			t.Fatal("no error")
		}
		v.f.Fail = nil
		orphan = v.put(time.Now(), time.Now().Add(day)) // the server had made it
		if orphan == "" || cr.Annotations[AnnotationOrphansSince] == "" {
			t.Fatalf("annotations = %v", cr.Annotations)
		}
	}
	if created, err := v.reconcile(cr); !created || err != nil {
		t.Fatal(err)
	}
	got := v.ids()
	if len(got) != 2 || v.f.Get("token", other) == nil || v.f.Get("token", meta.GetExternalName(cr)) == nil {
		t.Errorf("tokens = %v, want %s and %s", got, other, meta.GetExternalName(cr))
	}
	if cr.Annotations[AnnotationOrphansSince] != "" {
		t.Error("the mark stays")
	}

	// A provider that stopped in the middle of a create.
	cr = v.token()
	meta.SetExternalCreatePending(cr, time.Now())
	stopped := v.put(time.Now(), time.Now().Add(day))
	if _, err := v.reconcile(cr); err != nil || v.f.Get("token", stopped) != nil {
		t.Errorf("the token of the interrupted create stays: %v", err)
	}

	// A refusal leaves nothing behind.
	cr = v.token()
	v.f.Fail = func(r *http.Request) int { return map[string]int{http.MethodPost: 422}[r.Method] }
	if _, err := v.reconcile(cr); err == nil || cr.Annotations[AnnotationOrphansSince] != "" {
		t.Errorf("err = %v, annotations %v", err, cr.Annotations)
	}
}

func TestTokenRenewal(t *testing.T) {
	v := newTokenEnv(t)
	cr := v.token()
	old := v.put(time.Now().Add(-61*day), time.Now().Add(29*day))
	meta.SetExternalName(cr, old)
	v.secret(map[string][]byte{"token": []byte("x")})
	for _, days := range []*int64{nil, mrtest.Ptr[int64](28)} {
		cr.Spec.ForProvider.RenewBeforeDays = days
		if created, _ := v.reconcile(cr); created {
			t.Fatal("renewed too early")
		}
	}
	cr.Spec.ForProvider.RenewBeforeDays = mrtest.Ptr[int64](30)
	if created, err := v.reconcile(cr); !created || err != nil {
		t.Fatalf("not renewed: %v", err)
	}
	if v.f.Get("token", old) == nil {
		t.Error("the old token was revoked")
	}
	e := &tokenExternal{c: mrtest.Client(t, v.f), secrets: v.kube}
	if _, err := e.Delete(context.Background(), cr); err != nil || len(v.ids()) != 0 {
		t.Errorf("tokens after delete = %v, %v", v.ids(), err)
	}
}
