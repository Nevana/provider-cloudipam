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
	"net/url"
	"strings"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr"
)

const (
	usersPath     = "/v1/iam/users"
	userPath      = usersPath + "/%s"
	localProvider = "local"
)

type userExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func userProvider(p v1alpha1.UserParameters) string {
	if p.Provider == nil {
		return localProvider
	}
	return *p.Provider
}

func (e *userExternal) Observe(ctx context.Context, cr *v1alpha1.User) (managed.ExternalObservation, error) {
	p := &cr.Spec.ForProvider
	o, found, err := mr.Observe(ctx, e.c, cr, userPath, func() (*cloudipam.User, error) {
		if p.Email == nil {
			return nil, nil
		}
		// The address is unique within a provider. Observing only, the provider may be any.
		anyProvider := p.Provider == nil && !mayCreate(cr)
		var match *cloudipam.User
		err := cloudipam.Each(ctx, e.c, usersPath, url.Values{"q": {*p.Email}}, func(u *cloudipam.User) error {
			if !strings.EqualFold(u.Email, *p.Email) || !anyProvider && u.Provider != userProvider(*p) {
				return nil
			}
			if match != nil {
				return errors.New("several users have this address; set spec.forProvider.provider")
			}
			match = u
			return nil
		})
		if err != nil {
			return nil, err
		}
		return match, nil
	})
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe user")
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	if found {
		meta.SetExternalName(cr, o.ID)
	}
	cr.Status.AtProvider = v1alpha1.UserObservation{ID: o.ID, Email: o.Email, Provider: o.Provider, DisplayName: o.DisplayName,
		Disabled: o.Disabled, SuperAdmin: o.SuperAdmin, Revision: o.Revision}
	li := mr.Any(mr.LateInitStr(&p.Email, o.Email), mr.LateInitStr(&p.Provider, o.Provider), mr.LateInitStr(&p.DisplayName, o.DisplayName),
		mr.LateInitBool(&p.Disabled, o.Disabled))
	cr.SetConditions(xpv2.Available())
	d := userDiff(cr)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(), ResourceLateInitialized: li || found, Diff: d.String()}, nil
}

func userDiff(cr *v1alpha1.User) *mr.Diff {
	p, a := cr.Spec.ForProvider, cr.Status.AtProvider
	d := mr.NewDiff()
	if !strings.EqualFold(mr.Deref(p.Email), a.Email) {
		d.Str("email", "email", p.Email, a.Email)
	}
	d.Str("displayName", "display_name", p.DisplayName, a.DisplayName)
	d.Bool("disabled", "disabled", p.Disabled, a.Disabled)
	return d
}

// Create mails an invitation to local users, who have no other way to get a
// password. The answer holds no link and no password.
func (e *userExternal) Create(ctx context.Context, cr *v1alpha1.User) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	body := map[string]any{"email": mr.Deref(p.Email), "provider": userProvider(p)}
	mr.Put(body, "display_name", p.DisplayName)
	if userProvider(p) == localProvider {
		body["invite"] = true
	}
	o, err := cloudipam.Send[cloudipam.User](ctx, e.c, http.MethodPost, usersPath, body, 0)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot create user")
	}
	meta.SetExternalName(cr, o.ID)
	return managed.ExternalCreation{}, nil // a disabled user is created enabled; the next reconcile disables it
}

func (e *userExternal) Update(ctx context.Context, cr *v1alpha1.User) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, errors.Wrap(mr.Patch(ctx, e.c, cr, userPath, userDiff(cr), cr.Status.AtProvider.Revision), "cannot update user")
}

func (e *userExternal) Delete(ctx context.Context, cr *v1alpha1.User) (managed.ExternalDelete, error) {
	return managed.ExternalDelete{}, errors.Wrap(mr.Delete(ctx, e.c, cr, userPath, 0, false), "cannot delete user")
}
