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
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam/fakeipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr/mrtest"
)

func TestUser(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &userExternal{c: mrtest.Client(t, f)}
	newUser := func(email string) *v1alpha1.User {
		return &v1alpha1.User{Spec: v1alpha1.UserSpec{ForProvider: v1alpha1.UserParameters{Email: &email}}}
	}

	// A local user is invited by mail, once.
	cr := newUser("Dana@example.com")
	cr.Spec.ForProvider.Disabled = mrtest.Ptr(true)
	if r := mrtest.Converge(t, e, cr); r.Creates != 1 || r.Updates != 1 || !cr.Status.AtProvider.Disabled {
		t.Errorf("%+v, %+v", r, cr.Status.AtProvider)
	}
	o := f.Get("user", meta.GetExternalName(cr))
	if o["invite"] != true || o["provider"] != "local" {
		t.Errorf("created with %v", o)
	}
	f.Mu.Lock()
	f.Objects["user"][meta.GetExternalName(cr)]["email"] = "dana@example.com" // as the server stores it
	f.Mu.Unlock()
	if r := mrtest.Converge(t, e, cr); r.Updates != 0 {
		t.Error("the case of the address caused an update")
	}
	if _, err := e.Delete(context.Background(), cr); err != nil || f.Get("user", meta.GetExternalName(cr)) != nil {
		t.Errorf("delete: %v", err)
	}

	federated := newUser("fay@example.com")
	federated.Spec.ForProvider.Provider = mrtest.Ptr("entra")
	mrtest.Converge(t, e, federated)
	if o := f.Get("user", meta.GetExternalName(federated)); o["invite"] != nil || o["provider"] != "entra" {
		t.Errorf("created with %v", o)
	}

	// Observed only, a user is found whatever provider it has.
	id := f.Put("user", map[string]any{"email": "gil@example.com", "provider": "google"})
	f.Put("user", map[string]any{"email": "gil@example.com.org", "provider": "google"})
	seen := newUser("gil@example.com")
	seen.Spec.ManagementPolicies = xpv2.ManagementPolicies{xpv2.ManagementActionObserve}
	if obs, err := e.Observe(context.Background(), seen); err != nil || !obs.ResourceExists || meta.GetExternalName(seen) != id {
		t.Errorf("obs = %+v, name %q, %v", obs, meta.GetExternalName(seen), err)
	}
}
