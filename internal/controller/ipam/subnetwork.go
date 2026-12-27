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

const subnetworkPath = "/v1/subnetworks/%s"

// SetupSubnetwork adds the Subnetwork controller.
func SetupSubnetwork(mgr ctrl.Manager, o mr.Options) error {
	return mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.Subnetwork]{
		GVK: v1alpha1.SubnetworkGroupVersionKind, GroupKind: v1alpha1.SubnetworkGroupKind,
		Object: &v1alpha1.Subnetwork{}, List: &v1alpha1.SubnetworkList{}, Deterministic: true,
		Parent: &mr.ParentField[*v1alpha1.Subnetwork]{Name: "stageId",
			Of: func(cr *v1alpha1.Subnetwork) **string { return &cr.Spec.ForProvider.StageID }},
		External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.Subnetwork] {
			return &subnetworkExternal{c: c}
		},
	})
}

type subnetworkExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *subnetworkExternal) Observe(ctx context.Context, cr *v1alpha1.Subnetwork) (managed.ExternalObservation, error) {
	p := &cr.Spec.ForProvider
	o, found, err := observe(ctx, e.c, cr, subnetworkPath, "ipam.subnetworks.get", "stage",
		parentOf(cr.Status.AtProvider.StageID, p.StageID), func() (*cloudipam.Subnetwork, error) {
			return findChild(ctx, e.c, "/v1/stages/%s/subnetworks", p.StageID, p.Name, func(o *cloudipam.Subnetwork) string { return o.Name })
		})
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe subnetwork")
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	if found {
		meta.SetExternalName(cr, o.ID)
	}
	region, cloudRef := mr.Deref(o.Region), mr.Deref(o.CloudRef)
	cr.Status.AtProvider = v1alpha1.SubnetworkObservation{
		Meta: meta2(o.ID, o.Meta), StageID: o.StageID, Name: o.Name, SubnetType: o.SubnetType, CIDR: o.CIDR,
		Region: region, CloudRef: cloudRef, Description: o.Description, Labels: o.Labels,
		TotalAddresses: o.TotalAddresses, UsableAddresses: o.UsableAddresses, SecondaryRangeCount: o.SecondaryRangeCount,
	}
	li := mr.Any(
		mr.LateInitStr(&p.StageID, o.StageID), mr.LateInitStr(&p.Name, o.Name), mr.LateInitStr(&p.SubnetType, o.SubnetType),
		mr.LateInitStr(&p.Region, region), mr.LateInitStr(&p.CloudRef, cloudRef),
		mr.LateInitStr(&p.Description, o.Description), mr.LateInitMap(&p.Labels, o.Labels),
	)
	if p.PrefixLength == nil {
		li = mr.LateInitStr(&p.CIDR, o.CIDR) || li
	}
	cr.SetConditions(xpv2.Available())
	d := subnetworkDiff(cr)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(),
		ResourceLateInitialized: li || found, Diff: d.String()}, nil
}

func subnetworkDiff(cr *v1alpha1.Subnetwork) *mr.Diff {
	p, a := cr.Spec.ForProvider, cr.Status.AtProvider
	d := mr.NewDiff()
	d.Parent("stageId", p.StageID, a.StageID)
	d.Str("name", "name", p.Name, a.Name)
	d.Str("subnetType", "subnet_type", p.SubnetType, a.SubnetType)
	d.CIDR(p.CIDR, a.CIDR)
	d.PrefixLength(p.PrefixLength, a.CIDR)
	d.Str("description", "description", p.Description, a.Description)
	d.Map("labels", "labels", p.Labels, a.Labels)
	// An empty region or cloudRef clears the value (JSON null).
	for _, f := range []struct {
		field, json string
		want        *string
		got         string
	}{{"region", "region", p.Region, a.Region}, {"cloudRef", "cloud_ref", p.CloudRef, a.CloudRef}} {
		d.Str(f.field, f.json, f.want, f.got)
		if v, ok := d.Body[f.json]; ok && v == "" {
			d.Body[f.json] = nil
		}
	}
	return d
}

func (e *subnetworkExternal) Create(ctx context.Context, cr *v1alpha1.Subnetwork) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	if p.StageID == nil {
		return managed.ExternalCreation{}, errors.New("spec.forProvider.stageId is not resolved yet")
	}
	if p.CIDR == nil && p.PrefixLength == nil {
		return managed.ExternalCreation{}, errors.New("set spec.forProvider.cidr or spec.forProvider.prefixLength")
	}
	body := map[string]any{"name": mr.Deref(p.Name), "subnet_type": mr.Deref(p.SubnetType)}
	mr.Put(body, "cidr", p.CIDR)
	mr.Put(body, "prefix_length", p.PrefixLength)
	for k, v := range map[string]*string{"region": p.Region, "cloud_ref": p.CloudRef} {
		if v != nil && *v != "" {
			body[k] = *v
		}
	}
	mr.Put(body, "description", p.Description)
	mr.PutMap(body, "labels", p.Labels)
	o, err := cloudipam.Send[cloudipam.Subnetwork](ctx, e.c, http.MethodPost, cloudipam.Path("/v1/stages/%s/subnetworks", *p.StageID), body, 0)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot create subnetwork")
	}
	meta.SetExternalName(cr, o.ID)
	return managed.ExternalCreation{}, nil
}

func (e *subnetworkExternal) Update(ctx context.Context, cr *v1alpha1.Subnetwork) (managed.ExternalUpdate, error) {
	err := mr.Patch(ctx, e.c, cr, subnetworkPath, subnetworkDiff(cr), cr.Status.AtProvider.Revision)
	return managed.ExternalUpdate{}, errors.Wrap(err, "cannot update subnetwork")
}

func (e *subnetworkExternal) Delete(ctx context.Context, cr *v1alpha1.Subnetwork) (managed.ExternalDelete, error) {
	err := mr.Delete(ctx, e.c, cr, subnetworkPath, cr.Status.AtProvider.Revision, false)
	return managed.ExternalDelete{}, errors.Wrap(err, "cannot delete subnetwork")
}
