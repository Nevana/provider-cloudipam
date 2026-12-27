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

const blockPath = "/v1/blocks/%s"

// SetupBlock adds the Block controller.
func SetupBlock(mgr ctrl.Manager, o mr.Options) error {
	return mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.Block]{
		GVK: v1alpha1.BlockGroupVersionKind, GroupKind: v1alpha1.BlockGroupKind,
		Object: &v1alpha1.Block{}, List: &v1alpha1.BlockList{}, Deterministic: true,
		Parent: &mr.ParentField[*v1alpha1.Block]{Name: "orgId",
			Of: func(cr *v1alpha1.Block) **string { return &cr.Spec.ForProvider.OrgID }},
		External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.Block] { return &blockExternal{c: c} },
	})
}

type blockExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *blockExternal) Observe(ctx context.Context, cr *v1alpha1.Block) (managed.ExternalObservation, error) {
	p := &cr.Spec.ForProvider
	o, found, err := observe(ctx, e.c, cr, blockPath, "ipam.blocks.get", "org",
		parentOf(cr.Status.AtProvider.OrgID, p.OrgID), func() (*cloudipam.Block, error) {
			return findChild(ctx, e.c, "/v1/orgs/%s/blocks", p.OrgID, p.Name, func(o *cloudipam.Block) string { return o.Name })
		})
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe block")
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	if found {
		meta.SetExternalName(cr, o.ID)
	}
	cr.Status.AtProvider = v1alpha1.BlockObservation{
		Meta: meta2(o.ID, o.Meta), OrgID: o.OrgID, Name: o.Name, CIDR: o.CIDR, Description: o.Description,
		Labels: o.Labels, DeletionProtection: o.DeletionProtection, Capacity: capacity(o.Capacity),
	}
	li := mr.Any(
		mr.LateInitStr(&p.OrgID, o.OrgID), mr.LateInitStr(&p.Name, o.Name), mr.LateInitStr(&p.CIDR, o.CIDR),
		mr.LateInitStr(&p.Description, o.Description), mr.LateInitMap(&p.Labels, o.Labels),
		mr.LateInitBool(&p.DeletionProtection, o.DeletionProtection),
	)
	cr.SetConditions(xpv2.Available())
	d := blockDiff(cr)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(),
		ResourceLateInitialized: li || found, Diff: d.String()}, nil
}

func blockDiff(cr *v1alpha1.Block) *mr.Diff {
	p, a := cr.Spec.ForProvider, cr.Status.AtProvider
	d := mr.NewDiff()
	d.Parent("orgId", p.OrgID, a.OrgID)
	d.Str("name", "name", p.Name, a.Name)
	d.CIDR(p.CIDR, a.CIDR)
	d.Str("description", "description", p.Description, a.Description)
	d.Map("labels", "labels", p.Labels, a.Labels)
	d.Bool("deletionProtection", "deletion_protection", p.DeletionProtection, a.DeletionProtection)
	return d
}

func (e *blockExternal) Create(ctx context.Context, cr *v1alpha1.Block) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	if p.OrgID == nil {
		return managed.ExternalCreation{}, errors.New("spec.forProvider.orgId is not resolved yet")
	}
	body := map[string]any{"name": mr.Deref(p.Name), "cidr": mr.Deref(p.CIDR)}
	mr.Put(body, "description", p.Description)
	mr.PutMap(body, "labels", p.Labels)
	mr.Put(body, "deletion_protection", p.DeletionProtection)
	o, err := cloudipam.Send[cloudipam.Block](ctx, e.c, http.MethodPost, cloudipam.Path("/v1/orgs/%s/blocks", *p.OrgID), body, 0)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot create block")
	}
	meta.SetExternalName(cr, o.ID)
	return managed.ExternalCreation{}, nil
}

func (e *blockExternal) Update(ctx context.Context, cr *v1alpha1.Block) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, errors.Wrap(mr.Patch(ctx, e.c, cr, blockPath, blockDiff(cr), cr.Status.AtProvider.Revision), "cannot update block")
}

func (e *blockExternal) Delete(ctx context.Context, cr *v1alpha1.Block) (managed.ExternalDelete, error) {
	err := mr.Delete(ctx, e.c, cr, blockPath, cr.Status.AtProvider.Revision, mr.Deref(cr.Spec.ForProvider.RecursiveDelete))
	return managed.ExternalDelete{}, errors.Wrap(err, "cannot delete block")
}
