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

// Package catalog reconciles the admin catalogs: hyperscalers, stage types
// and subnet types. Their external name is the slug and defaults to
// metadata.name.
package catalog

import (
	"context"
	"net/http"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ctrl "sigs.k8s.io/controller-runtime"

	v1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/catalog/v1alpha1"
	"github.com/Nevana/provider-cloud-ipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/mr"
)

// Setup adds the catalog controllers.
func Setup(mgr ctrl.Manager, o mr.Options) error {
	if err := mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.Hyperscaler]{
		GVK: v1alpha1.HyperscalerGroupVersionKind, GroupKind: v1alpha1.HyperscalerGroupKind,
		Object: &v1alpha1.Hyperscaler{}, List: &v1alpha1.HyperscalerList{}, ExternalNameIsName: true, Deterministic: true,
		External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.Hyperscaler] {
			return &hyperscalerExternal{c: c}
		},
	}); err != nil {
		return err
	}
	if err := mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.StageType]{
		GVK: v1alpha1.StageTypeGroupVersionKind, GroupKind: v1alpha1.StageTypeGroupKind,
		Object: &v1alpha1.StageType{}, List: &v1alpha1.StageTypeList{}, ExternalNameIsName: true, Deterministic: true,
		External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.StageType] {
			return &entryExternal[*v1alpha1.StageType]{c: c, path: "/v1/stage-types", what: "stage type", fields: stageTypeFields}
		},
	}); err != nil {
		return err
	}
	return mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.SubnetType]{
		GVK: v1alpha1.SubnetTypeGroupVersionKind, GroupKind: v1alpha1.SubnetTypeGroupKind,
		Object: &v1alpha1.SubnetType{}, List: &v1alpha1.SubnetTypeList{}, ExternalNameIsName: true, Deterministic: true,
		External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.SubnetType] {
			return &entryExternal[*v1alpha1.SubnetType]{c: c, path: "/v1/subnet-types", what: "subnet type", fields: subnetTypeFields}
		},
	})
}

func meta2(m cloudipam.Meta, slug string) v1alpha1.Meta {
	return v1alpha1.Meta{Slug: slug, Revision: m.Revision, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt}
}

// ── Hyperscaler ────────────────────────────────────────────────────────────

const hyperscalerPath = "/v1/hyperscalers/%s"

type hyperscalerExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *hyperscalerExternal) Observe(ctx context.Context, cr *v1alpha1.Hyperscaler) (managed.ExternalObservation, error) {
	o, _, err := mr.Observe[cloudipam.Hyperscaler](ctx, e.c, cr, hyperscalerPath, nil)
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe hyperscaler")
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	p := &cr.Spec.ForProvider
	cr.Status.AtProvider = v1alpha1.HyperscalerObservation{Meta: meta2(o.Meta, o.Slug), DisplayName: o.DisplayName,
		Description: o.Description, ReservedIPsPerSubnet: o.ReservedIPsPerSubnet, Enabled: o.Enabled, OrgCount: o.OrgCount}
	li := mr.Any(mr.LateInitStr(&p.DisplayName, o.DisplayName), mr.LateInitStr(&p.Description, o.Description),
		mr.LateInitInt(&p.ReservedIPsPerSubnet, o.ReservedIPsPerSubnet), mr.LateInitBool(&p.Enabled, o.Enabled))
	cr.SetConditions(xpv2.Available())
	d := hyperscalerDiff(cr)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(), ResourceLateInitialized: li, Diff: d.String()}, nil
}

func hyperscalerDiff(cr *v1alpha1.Hyperscaler) *mr.Diff {
	p, a := cr.Spec.ForProvider, cr.Status.AtProvider
	d := mr.NewDiff()
	d.Str("displayName", "display_name", p.DisplayName, a.DisplayName)
	d.Str("description", "description", p.Description, a.Description)
	d.Int("reservedIpsPerSubnet", "reserved_ips_per_subnet", p.ReservedIPsPerSubnet, a.ReservedIPsPerSubnet)
	d.Bool("enabled", "enabled", p.Enabled, a.Enabled)
	return d
}

func (e *hyperscalerExternal) Create(ctx context.Context, cr *v1alpha1.Hyperscaler) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	body := map[string]any{"slug": meta.GetExternalName(cr), "display_name": mr.Deref(p.DisplayName)}
	mr.Put(body, "description", p.Description)
	mr.Put(body, "reserved_ips_per_subnet", p.ReservedIPsPerSubnet)
	mr.Put(body, "enabled", p.Enabled)
	_, err := cloudipam.Send[cloudipam.Hyperscaler](ctx, e.c, http.MethodPost, "/v1/hyperscalers", body, 0)
	return managed.ExternalCreation{}, errors.Wrap(err, "cannot create hyperscaler")
}

func (e *hyperscalerExternal) Update(ctx context.Context, cr *v1alpha1.Hyperscaler) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, errors.Wrap(mr.Patch(ctx, e.c, cr, hyperscalerPath, hyperscalerDiff(cr), cr.Status.AtProvider.Revision),
		"cannot update hyperscaler")
}

func (e *hyperscalerExternal) Delete(ctx context.Context, cr *v1alpha1.Hyperscaler) (managed.ExternalDelete, error) {
	return managed.ExternalDelete{}, errors.Wrap(mr.Delete(ctx, e.c, cr, hyperscalerPath, cr.Status.AtProvider.Revision, false),
		"cannot delete hyperscaler") // 409 while orgs use it
}

// ── Stage and subnet types ─────────────────────────────────────────────────

// entryExternal reconciles a stage type or a subnet type; fields gives access
// to the parameters and observation of the concrete kind.
type entryExternal[T resource.ModernManaged] struct {
	mr.NopDisconnect
	c      *cloudipam.Client
	path   string // collection, e.g. /v1/stage-types
	what   string
	fields func(T) (*v1alpha1.CatalogEntryParameters, *v1alpha1.CatalogEntryObservation)
}

func stageTypeFields(cr *v1alpha1.StageType) (*v1alpha1.CatalogEntryParameters, *v1alpha1.CatalogEntryObservation) {
	return &cr.Spec.ForProvider.CatalogEntryParameters, &cr.Status.AtProvider.CatalogEntryObservation
}

func subnetTypeFields(cr *v1alpha1.SubnetType) (*v1alpha1.CatalogEntryParameters, *v1alpha1.CatalogEntryObservation) {
	return &cr.Spec.ForProvider.CatalogEntryParameters, &cr.Status.AtProvider.CatalogEntryObservation
}

func entryDiff(p *v1alpha1.CatalogEntryParameters, a *v1alpha1.CatalogEntryObservation) *mr.Diff {
	d := mr.NewDiff()
	d.Str("displayName", "display_name", p.DisplayName, a.DisplayName)
	d.Str("description", "description", p.Description, a.Description)
	d.Int("sortOrder", "sort_order", p.SortOrder, a.SortOrder)
	d.Bool("isDefault", "is_default", p.IsDefault, a.IsDefault)
	return d
}

func (e *entryExternal[T]) Observe(ctx context.Context, cr T) (managed.ExternalObservation, error) {
	o, _, err := mr.Observe[cloudipam.CatalogEntry](ctx, e.c, cr, e.path+"/%s", nil)
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrapf(err, "cannot observe %s", e.what)
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	p, a := e.fields(cr)
	*a = v1alpha1.CatalogEntryObservation{Meta: meta2(o.Meta, o.Slug), DisplayName: o.DisplayName, Description: o.Description,
		SortOrder: o.SortOrder, IsDefault: o.IsDefault, UsageCount: o.UsageCount}
	li := mr.Any(mr.LateInitStr(&p.DisplayName, o.DisplayName), mr.LateInitStr(&p.Description, o.Description),
		mr.LateInitInt(&p.SortOrder, o.SortOrder), mr.LateInitBool(&p.IsDefault, o.IsDefault))
	cr.SetConditions(xpv2.Available())
	d := entryDiff(p, a)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(), ResourceLateInitialized: li, Diff: d.String()}, nil
}

func (e *entryExternal[T]) Create(ctx context.Context, cr T) (managed.ExternalCreation, error) {
	p, _ := e.fields(cr)
	body := map[string]any{"slug": meta.GetExternalName(cr), "display_name": mr.Deref(p.DisplayName)}
	mr.Put(body, "description", p.Description)
	mr.Put(body, "sort_order", p.SortOrder)
	mr.Put(body, "is_default", p.IsDefault)
	_, err := cloudipam.Send[cloudipam.CatalogEntry](ctx, e.c, http.MethodPost, e.path, body, 0)
	return managed.ExternalCreation{}, errors.Wrapf(err, "cannot create %s", e.what)
}

func (e *entryExternal[T]) Update(ctx context.Context, cr T) (managed.ExternalUpdate, error) {
	p, a := e.fields(cr)
	return managed.ExternalUpdate{}, errors.Wrapf(mr.Patch(ctx, e.c, cr, e.path+"/%s", entryDiff(p, a), a.Revision), "cannot update %s", e.what)
}

func (e *entryExternal[T]) Delete(ctx context.Context, cr T) (managed.ExternalDelete, error) {
	_, a := e.fields(cr)
	return managed.ExternalDelete{}, errors.Wrapf(mr.Delete(ctx, e.c, cr, e.path+"/%s", a.Revision, false), "cannot delete %s", e.what)
}
