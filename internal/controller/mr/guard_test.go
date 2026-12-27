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

package mr

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/Nevana/provider-cloudipam/apis"
	ipamv1alpha1 "github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
)

// poster creates with one POST and observes an object that exists.
type poster struct {
	managed.TypedExternalClient[*ipamv1alpha1.Block]
	c *cloudipam.Client
}

func (p poster) Create(ctx context.Context, _ *ipamv1alpha1.Block) (managed.ExternalCreation, error) {
	return managed.ExternalCreation{}, p.c.Do(ctx, http.MethodPost, "/v1/orgs/o/blocks", map[string]any{}, 0, &struct{}{})
}

func (poster) Observe(context.Context, *ipamv1alpha1.Block) (managed.ExternalObservation, error) {
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true}, nil
}

func TestUnconfirmedCreate(t *testing.T) {
	hijack := func(w http.ResponseWriter, _ *http.Request) {
		if c, _, err := w.(http.Hijacker).Hijack(); err == nil {
			_ = c.Close()
		}
	}
	status := func(code int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(body))
		}
	}
	for name, tc := range map[string]struct {
		answer http.HandlerFunc
		want   bool
	}{
		"connection lost": {hijack, true},
		"bad gateway":     {status(502, "<html>"), true},
		"gateway timeout": {status(504, ""), true},
		"broken answer":   {status(201, `{"id":`), true},
		"refused":         {status(409, `{"title":"name taken"}`), false},
		"invalid":         {status(422, `{"title":"bad cidr"}`), false},
	} {
		srv := httptest.NewServer(tc.answer)
		c, err := cloudipam.New(cloudipam.Config{URL: srv.URL, Token: "t"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		cr := &ipamv1alpha1.Block{}
		g := &guard[*ipamv1alpha1.Block]{TypedExternalClient: poster{c: c}}
		if _, err := g.Create(context.Background(), cr); err == nil {
			t.Errorf("%s: no error", name)
		}
		if _, ok := cr.Annotations[AnnotationUnconfirmed]; ok != tc.want {
			t.Errorf("%s: marked as unconfirmed = %v, want %v", name, ok, tc.want)
		}
		if tc.want { // found: the mark goes, and the reconciler saves that
			if o, _ := g.Observe(context.Background(), cr); !o.ResourceLateInitialized || cr.Annotations[AnnotationUnconfirmed] != "" {
				t.Errorf("%s: the mark stays: %+v %v", name, o, cr.Annotations)
			}
		}
		srv.Close()
	}

	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = l.Close()
	c, err := cloudipam.New(cloudipam.Config{URL: "http://" + l.Addr().String(), Token: "t"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Do(context.Background(), http.MethodPost, "/v1/orgs", map[string]any{}, 0, nil); err == nil || cloudipam.IsUnconfirmed(err) {
		t.Errorf("nothing listens: %v, want an error that is certain", err)
	}
}

func TestMovedParent(t *testing.T) {
	s := runtime.NewScheme()
	_ = apis.AddToScheme(s)
	org := func(name, id string) *ipamv1alpha1.Org {
		o := &ipamv1alpha1.Org{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: name, Labels: map[string]string{"org": name}}}
		if id != "" {
			meta.SetExternalName(o, id)
		}
		return o
	}
	kube := fake.NewClientBuilder().WithScheme(s).WithObjects(org("one", "id-1"), org("same", "id-1"), org("two", "id-2"), org("new", "")).Build()
	parent := &ParentField[*ipamv1alpha1.Block]{Name: "orgId", Of: func(b *ipamv1alpha1.Block) **string { return &b.Spec.ForProvider.OrgID }}

	for name, moved := range map[string]bool{"one": false, "same": false, "two": true, "new": false, "missing": false} {
		for _, selector := range []bool{false, true} {
			b := &ipamv1alpha1.Block{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "main"}}
			meta.SetExternalName(b, "block-1")
			b.Spec.ForProvider.OrgID = ptr("id-1")
			b.Spec.ForProvider.OrgIDRef = &xpv2.NamespacedReference{Name: name}
			if selector {
				b.Spec.ForProvider.OrgIDRef = nil
				b.Spec.ForProvider.OrgIDSelector = &xpv2.NamespacedSelector{MatchLabels: map[string]string{"org": name}}
			}
			err := movedTo(context.Background(), kube, b, parent)
			if (err != nil) != moved {
				t.Errorf("%s (selector %v): %v, want moved = %v", name, selector, err, moved)
			}
			if err != nil && !strings.Contains(err.Error(), "(id-2)") {
				t.Errorf("message = %v", err)
			}
			if *b.Spec.ForProvider.OrgID != "id-1" {
				t.Error("the managed resource was changed")
			}
		}
	}

	b := &ipamv1alpha1.Block{}
	g := &guard[*ipamv1alpha1.Block]{TypedExternalClient: poster{}, moved: context.Canceled}
	if o, err := g.Observe(context.Background(), b); err != nil || o.ResourceUpToDate {
		t.Errorf("obs = %+v, %v; want a difference", o, err)
	}
	if _, err := g.Update(context.Background(), b); err == nil {
		t.Error("updated below the old parent")
	}
}
