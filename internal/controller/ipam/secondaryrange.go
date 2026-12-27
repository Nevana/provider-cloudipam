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

const secondaryRangePath = "/v1/secondary-ranges/%s"

// SetupSecondaryRange adds the SecondaryRange controller.
func SetupSecondaryRange(mgr ctrl.Manager, o mr.Options) error {
	return mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.SecondaryRange]{
		GVK: v1alpha1.SecondaryRangeGroupVersionKind, GroupKind: v1alpha1.SecondaryRangeGroupKind,
		Object: &v1alpha1.SecondaryRange{}, List: &v1alpha1.SecondaryRangeList{}, Deterministic: true,
		Parent: &mr.ParentField[*v1alpha1.SecondaryRange]{Name: "subnetworkId",
			Of: func(cr *v1alpha1.SecondaryRange) **string { return &cr.Spec.ForProvider.SubnetworkID }},
		External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.SecondaryRange] {
			return &secondaryRangeExternal{c: c}
		},
	})
}

type secondaryRangeExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *secondaryRangeExternal) Observe(ctx context.Context, cr *v1alpha1.SecondaryRange) (managed.ExternalObservation, error) {
	p := &cr.Spec.ForProvider
	o, found, err := observe(ctx, e.c, cr, secondaryRangePath, "ipam.secondaryRanges.get", "subnetwork",
		parentOf(cr.Status.AtProvider.SubnetworkID, p.SubnetworkID), func() (*cloudipam.SecondaryRange, error) {
			return findChild(ctx, e.c, "/v1/subnetworks/%s/secondary-ranges", p.SubnetworkID, p.Name,
				func(o *cloudipam.SecondaryRange) string { return o.Name })
		})
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe secondary range")
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	if found {
		meta.SetExternalName(cr, o.ID)
	}
	cr.Status.AtProvider = v1alpha1.SecondaryRangeObservation{
		Meta: meta2(o.ID, o.Meta), SubnetworkID: o.SubnetworkID, Name: o.Name, Kind: o.Kind, CIDR: o.CIDR,
		Description: o.Description, Labels: o.Labels, TotalAddresses: o.TotalAddresses,
	}
	li := mr.Any(
		mr.LateInitStr(&p.SubnetworkID, o.SubnetworkID), mr.LateInitStr(&p.Name, o.Name), mr.LateInitStr(&p.Kind, o.Kind),
		mr.LateInitStr(&p.CIDR, o.CIDR), mr.LateInitStr(&p.Description, o.Description), mr.LateInitMap(&p.Labels, o.Labels),
	)
	cr.SetConditions(xpv2.Available())
	d := secondaryRangeDiff(cr)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(),
		ResourceLateInitialized: li || found, Diff: d.String()}, nil
}

func secondaryRangeDiff(cr *v1alpha1.SecondaryRange) *mr.Diff {
	p, a := cr.Spec.ForProvider, cr.Status.AtProvider
	d := mr.NewDiff()
	d.Parent("subnetworkId", p.SubnetworkID, a.SubnetworkID)
	d.Str("name", "name", p.Name, a.Name)
	d.Str("kind", "kind", p.Kind, a.Kind)
	d.CIDR(p.CIDR, a.CIDR)
	d.Str("description", "description", p.Description, a.Description)
	d.Map("labels", "labels", p.Labels, a.Labels)
	return d
}

func (e *secondaryRangeExternal) Create(ctx context.Context, cr *v1alpha1.SecondaryRange) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	if p.SubnetworkID == nil {
		return managed.ExternalCreation{}, errors.New("spec.forProvider.subnetworkId is not resolved yet")
	}
	body := map[string]any{"name": mr.Deref(p.Name), "kind": mr.Deref(p.Kind), "cidr": mr.Deref(p.CIDR)}
	mr.Put(body, "description", p.Description)
	mr.PutMap(body, "labels", p.Labels)
	o, err := cloudipam.Send[cloudipam.SecondaryRange](ctx, e.c, http.MethodPost,
		cloudipam.Path("/v1/subnetworks/%s/secondary-ranges", *p.SubnetworkID), body, 0)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot create secondary range")
	}
	meta.SetExternalName(cr, o.ID)
	return managed.ExternalCreation{}, nil
}

func (e *secondaryRangeExternal) Update(ctx context.Context, cr *v1alpha1.SecondaryRange) (managed.ExternalUpdate, error) {
	err := mr.Patch(ctx, e.c, cr, secondaryRangePath, secondaryRangeDiff(cr), cr.Status.AtProvider.Revision)
	return managed.ExternalUpdate{}, errors.Wrap(err, "cannot update secondary range")
}

func (e *secondaryRangeExternal) Delete(ctx context.Context, cr *v1alpha1.SecondaryRange) (managed.ExternalDelete, error) {
	err := mr.Delete(ctx, e.c, cr, secondaryRangePath, cr.Status.AtProvider.Revision, false)
	return managed.ExternalDelete{}, errors.Wrap(err, "cannot delete secondary range")
}
