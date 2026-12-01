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

// Package mrtest drives external clients against the fake server the way the
// managed reconciler does, for unit tests.
package mrtest

import (
	"context"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"

	"github.com/Nevana/provider-cloud-ipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloud-ipam/internal/clients/cloudipam/fakeipam"
)

// Client returns an API client for the fake.
func Client(t *testing.T, f *fakeipam.Server) *cloudipam.Client {
	t.Helper()
	c, err := cloudipam.New(cloudipam.Config{URL: f.URL, Token: fakeipam.Token, MaxRetries: 0}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Result sums up a Converge run.
type Result struct {
	Creates, Updates int
	Connection       managed.ConnectionDetails
	Last             managed.ExternalObservation
}

// Converge observes, then creates or updates, until the resource exists and is
// up to date. It fails the test when a call errors or nothing converges after
// a few rounds.
func Converge[T resource.Managed](t *testing.T, e managed.TypedExternalClient[T], cr T) Result {
	t.Helper()
	ctx := context.Background()
	var r Result
	r.Connection = managed.ConnectionDetails{}
	for range 5 {
		obs, err := e.Observe(ctx, cr)
		if err != nil {
			t.Fatalf("Observe: %v", err)
		}
		r.Last = obs
		for k, v := range obs.ConnectionDetails {
			r.Connection[k] = v
		}
		switch {
		case !obs.ResourceExists:
			c, err := e.Create(ctx, cr)
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			for k, v := range c.ConnectionDetails {
				r.Connection[k] = v
			}
			r.Creates++
		case obs.ResourceLateInitialized:
			// The reconciler persists the spec and observes again.
		case !obs.ResourceUpToDate:
			if _, err := e.Update(ctx, cr); err != nil {
				t.Fatalf("Update: %v", err)
			}
			r.Updates++
		default:
			return r
		}
	}
	t.Fatalf("no convergence after 5 rounds; last observation %+v", r.Last)
	return r
}

// Ptr returns a pointer to v.
func Ptr[T any](v T) *T { return &v }

// Deref returns *p, or the zero value.
func Deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
