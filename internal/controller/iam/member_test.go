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
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
)

// policyServer keeps the policy of one stage.
type policyServer struct {
	mu       sync.Mutex
	version  int
	bindings []cloudipam.Binding
	gone     bool // the node was deleted; the caller is no super admin
	onBlock  []string
	change   func(*policyServer) // somebody else, between a read and a write
	stale    int
	bad      string // a write that was not as it must be
}

func (s *policyServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var in struct {
		Etag     string                    `json:"etag"`
		Bindings []cloudipam.Binding       `json:"bindings"`
		Resource struct{ Kind, ID string } `json:"resource"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	write := func(status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	etag := fmt.Sprintf("v%d", s.version)
	switch {
	case r.URL.Path == "/v1/iam/test-permissions":
		write(200, map[string]any{"permissions": s.onBlock})
	case s.gone:
		write(403, map[string]any{"title": "Permission denied"})
	case r.URL.Path == "/v1/stages/stage-1":
		write(200, map[string]any{"id": "stage-1", "block_id": "block-1"})
	case r.Method == http.MethodGet:
		if r.URL.Query().Get("resource_kind") != "stage" || r.URL.Query().Get("resource_id") != "stage-1" {
			s.bad = r.URL.String()
		}
		write(200, cloudipam.Policy{Etag: etag, Bindings: s.bindings})
		if f := s.change; f != nil {
			s.change = nil
			f(s)
		}
	case in.Etag != etag:
		s.stale++
		write(412, map[string]any{"title": "stale"})
	default:
		if in.Resource.Kind != "stage" || in.Resource.ID != "stage-1" {
			s.bad = fmt.Sprint(in)
		}
		s.version++
		s.bindings = in.Bindings
		write(200, map[string]any{})
	}
}

func member(user string) *v1alpha1.IAMMember {
	stage, role := "stage-1", "roles/ipam.viewer"
	return &v1alpha1.IAMMember{Spec: v1alpha1.IAMMemberSpec{ForProvider: v1alpha1.IAMMemberParameters{StageID: &stage, Role: &role, UserID: &user}}}
}

func TestIAMMember(t *testing.T) {
	other := cloudipam.Binding{Role: "roles/ipam.owner", Members: []cloudipam.Member{{Type: "group", ID: "g"}}}
	s := &policyServer{bindings: []cloudipam.Binding{other, {Role: "roles/ipam.viewer", Members: []cloudipam.Member{{Type: "group", ID: "u0"}}}}}
	want := append(slices.Clone(s.bindings), cloudipam.Binding{Role: "roles/x", Members: []cloudipam.Member{{Type: "user", ID: "x"}}})
	srv := httptest.NewServer(s)
	defer srv.Close()
	c, err := cloudipam.New(cloudipam.Config{URL: srv.URL, Token: "t"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	exists := func(user string) bool {
		t.Helper()
		obs, err := (&memberExternal{c: c}).Observe(ctx, member(user))
		if err != nil {
			t.Fatal(err)
		}
		return obs.ResourceExists
	}
	if exists("u0") { // the group of that id has the role, the user has not
		t.Error("a member of another type was taken for the user")
	}

	// Many at once, while somebody else changes the policy, too.
	s.change = func(s *policyServer) {
		s.version++
		s.bindings = append(slices.Clone(s.bindings), cloudipam.Binding{Role: "roles/x", Members: []cloudipam.Member{{Type: "user", ID: "x"}}})
	}
	each := func(do func(e *memberExternal, cr *v1alpha1.IAMMember) error) {
		var wg sync.WaitGroup
		for i := range 20 {
			wg.Go(func() {
				if err := do(&memberExternal{c: c}, member(fmt.Sprintf("u%d", i))); err != nil {
					t.Errorf("u%d: %v", i, err)
				}
			})
		}
		wg.Wait()
	}
	each(func(e *memberExternal, cr *v1alpha1.IAMMember) error { _, err := e.Create(ctx, cr); return err })
	for i := range 20 {
		if !exists(fmt.Sprintf("u%d", i)) {
			t.Errorf("u%d has no access", i)
		}
	}
	if s.stale != 1 {
		t.Errorf("%d stale writes, want only the one caused by somebody else", s.stale)
	}
	each(func(e *memberExternal, cr *v1alpha1.IAMMember) error { _, err := e.Delete(ctx, cr); return err })
	if d := cmp.Diff(want, s.bindings); d != "" {
		t.Errorf("other grants changed: %s", d)
	}
	if s.bad != "" {
		t.Errorf("wrong request: %s", s.bad)
	}
	if len(policyLocks.held) != 0 {
		t.Errorf("locks left: %v", policyLocks.held)
	}
}

// The stage was deleted first, and the token is not a super admin's.
func TestIAMMemberOfDeletedNode(t *testing.T) {
	s := &policyServer{}
	srv := httptest.NewServer(s)
	defer srv.Close()
	c, err := cloudipam.New(cloudipam.Config{URL: srv.URL, Token: "t"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e, cr, ctx := &memberExternal{c: c}, member("u1"), context.Background()
	if _, err := e.Observe(ctx, cr); err != nil || cr.Status.AtProvider.Parent != "block/block-1" {
		t.Fatalf("status = %+v, %v", cr.Status.AtProvider, err)
	}
	s.gone = true
	if _, err := e.Observe(ctx, cr); err == nil {
		t.Error("a grant on an unreadable stage gives no error")
	}
	cr.DeletionTimestamp = &metav1.Time{Time: time.Now()}
	if _, err := e.Observe(ctx, cr); err == nil {
		t.Error("lost access was taken for a deleted stage")
	}
	s.onBlock = []string{getPolicy}
	if obs, err := e.Observe(ctx, cr); err != nil || obs.ResourceExists {
		t.Errorf("the managed resource cannot be deleted: %+v, %v", obs, err)
	}
}
