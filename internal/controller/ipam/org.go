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

// Package ipam reconciles the address hierarchy: orgs, blocks, stages,
// subnetworks and secondary ranges. Their external name is the UUID the
// server assigns. Without one, an object is looked up by name within its
// parent, so a create interrupted before the UUID was saved is recovered
// instead of failing with "name taken".
package ipam

import (
	"context"
	"net/http"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ctrl "sigs.k8s.io/controller-runtime"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr"
)

const orgPath = "/v1/orgs/%s"

// SetupOrg adds the Org controller.
func SetupOrg(mgr ctrl.Manager, o mr.Options) error {
	return mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.Org]{
		GVK: v1alpha1.OrgGroupVersionKind, GroupKind: v1alpha1.OrgGroupKind,
		Object: &v1alpha1.Org{}, List: &v1alpha1.OrgList{}, Deterministic: true,
		External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.Org] { return &orgExternal{c: c} },
	})
}

type orgExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *orgExternal) Observe(ctx context.Context, cr *v1alpha1.Org) (managed.ExternalObservation, error) {
	p := &cr.Spec.ForProvider
	o, found, err := observe(ctx, e.c, cr, orgPath, "ipam.orgs.get", "root",
		"", func() (*cloudipam.Org, error) {
			if p.Name == nil {
				return nil, nil
			}
			return mr.FindByName(ctx, e.c, "/v1/orgs", *p.Name, func(o *cloudipam.Org) string { return o.Name })
		})
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe org")
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	if found {
		meta.SetExternalName(cr, o.ID)
	}
	cr.Status.AtProvider = v1alpha1.OrgObservation{
		Meta: meta2(o.ID, o.Meta), Name: o.Name, DisplayName: o.DisplayName, Description: o.Description,
		Hyperscaler: o.Hyperscaler, Labels: o.Labels, DeletionProtection: o.DeletionProtection, BlockCount: o.BlockCount,
	}
	li := mr.Any(
		mr.LateInitStr(&p.Name, o.Name), mr.LateInitStr(&p.DisplayName, o.DisplayName),
		mr.LateInitStr(&p.Description, o.Description), mr.LateInitStr(&p.Hyperscaler, o.Hyperscaler),
		mr.LateInitMap(&p.Labels, o.Labels), mr.LateInitBool(&p.DeletionProtection, o.DeletionProtection),
	)
	cr.SetConditions(xpv2.Available())
	d := orgDiff(cr)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(),
		ResourceLateInitialized: li || found, Diff: d.String()}, nil
}

func orgDiff(cr *v1alpha1.Org) *mr.Diff {
	p, a := cr.Spec.ForProvider, cr.Status.AtProvider
	d := mr.NewDiff()
	d.Str("name", "name", p.Name, a.Name)
	d.Str("displayName", "display_name", p.DisplayName, a.DisplayName)
	d.Str("description", "description", p.Description, a.Description)
	d.Str("hyperscaler", "hyperscaler", p.Hyperscaler, a.Hyperscaler)
	d.Map("labels", "labels", p.Labels, a.Labels)
	d.Bool("deletionProtection", "deletion_protection", p.DeletionProtection, a.DeletionProtection)
	return d
}

func (e *orgExternal) Create(ctx context.Context, cr *v1alpha1.Org) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	body := map[string]any{"name": mr.Deref(p.Name), "hyperscaler": mr.Deref(p.Hyperscaler)}
	mr.Put(body, "display_name", p.DisplayName)
	mr.Put(body, "description", p.Description)
	mr.PutMap(body, "labels", p.Labels)
	mr.Put(body, "deletion_protection", p.DeletionProtection)
	o, err := cloudipam.Send[cloudipam.Org](ctx, e.c, http.MethodPost, "/v1/orgs", body, 0)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot create org")
	}
	meta.SetExternalName(cr, o.ID)
	return managed.ExternalCreation{}, nil
}

func (e *orgExternal) Update(ctx context.Context, cr *v1alpha1.Org) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, errors.Wrap(mr.Patch(ctx, e.c, cr, orgPath, orgDiff(cr), cr.Status.AtProvider.Revision), "cannot update org")
}

func (e *orgExternal) Delete(ctx context.Context, cr *v1alpha1.Org) (managed.ExternalDelete, error) {
	err := mr.Delete(ctx, e.c, cr, orgPath, cr.Status.AtProvider.Revision, mr.Deref(cr.Spec.ForProvider.RecursiveDelete))
	return managed.ExternalDelete{}, errors.Wrap(err, "cannot delete org")
}
