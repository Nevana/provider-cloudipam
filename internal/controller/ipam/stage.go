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
	"regexp"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ctrl "sigs.k8s.io/controller-runtime"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr"
)

const stagePath = "/v1/stages/%s"

// SetupStage adds the Stage controller.
func SetupStage(mgr ctrl.Manager, o mr.Options) error {
	return mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.Stage]{
		GVK: v1alpha1.StageGroupVersionKind, GroupKind: v1alpha1.StageGroupKind,
		Object: &v1alpha1.Stage{}, List: &v1alpha1.StageList{}, Deterministic: true,
		Parent: &mr.ParentField[*v1alpha1.Stage]{Name: "blockId",
			Of: func(cr *v1alpha1.Stage) **string { return &cr.Spec.ForProvider.BlockID }},
		External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.Stage] { return &stageExternal{c: c} },
	})
}

var slug = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// stageName defaults to metadata.name. The server could pick a name, too, but
// a stage without a known name cannot be found again after a lost answer.
func stageName(cr *v1alpha1.Stage) *string {
	if n := cr.Spec.ForProvider.Name; n != nil {
		return n
	}
	return &cr.Name
}

type stageExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *stageExternal) Observe(ctx context.Context, cr *v1alpha1.Stage) (managed.ExternalObservation, error) {
	p := &cr.Spec.ForProvider
	o, found, err := observe(ctx, e.c, cr, stagePath, "ipam.stages.get", "block",
		parentOf(cr.Status.AtProvider.BlockID, p.BlockID), func() (*cloudipam.Stage, error) {
			return findChild(ctx, e.c, "/v1/blocks/%s/stages", p.BlockID, stageName(cr), func(o *cloudipam.Stage) string { return o.Name })
		})
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe stage")
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	if found {
		meta.SetExternalName(cr, o.ID)
	}
	cr.Status.AtProvider = v1alpha1.StageObservation{
		Meta: meta2(o.ID, o.Meta), BlockID: o.BlockID, Name: o.Name, StageType: o.StageType, CIDR: o.CIDR,
		Description: o.Description, Labels: o.Labels, DeletionProtection: o.DeletionProtection, Capacity: capacity(o.Capacity),
	}
	li := mr.Any(
		mr.LateInitStr(&p.BlockID, o.BlockID), mr.LateInitStr(&p.Name, o.Name), mr.LateInitStr(&p.StageType, o.StageType),
		mr.LateInitStr(&p.Description, o.Description), mr.LateInitMap(&p.Labels, o.Labels),
		mr.LateInitBool(&p.DeletionProtection, o.DeletionProtection),
	)
	if p.PrefixLength == nil { // with prefixLength the server picked the cidr; it stays in the status only
		li = mr.LateInitStr(&p.CIDR, o.CIDR) || li
	}
	cr.SetConditions(xpv2.Available())
	d := stageDiff(cr)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(),
		ResourceLateInitialized: li || found, Diff: d.String()}, nil
}

func stageDiff(cr *v1alpha1.Stage) *mr.Diff {
	p, a := cr.Spec.ForProvider, cr.Status.AtProvider
	d := mr.NewDiff()
	d.Parent("blockId", p.BlockID, a.BlockID)
	d.Str("name", "name", p.Name, a.Name)
	d.Str("stageType", "stage_type", p.StageType, a.StageType)
	d.CIDR(p.CIDR, a.CIDR)
	d.PrefixLength(p.PrefixLength, a.CIDR)
	d.Str("description", "description", p.Description, a.Description)
	d.Map("labels", "labels", p.Labels, a.Labels)
	d.Bool("deletionProtection", "deletion_protection", p.DeletionProtection, a.DeletionProtection)
	return d
}

func (e *stageExternal) Create(ctx context.Context, cr *v1alpha1.Stage) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	if p.BlockID == nil {
		return managed.ExternalCreation{}, errors.New("spec.forProvider.blockId is not resolved yet")
	}
	if p.CIDR == nil && p.PrefixLength == nil {
		return managed.ExternalCreation{}, errors.New("set spec.forProvider.cidr or spec.forProvider.prefixLength")
	}
	name := *stageName(cr)
	if !slug.MatchString(name) {
		return managed.ExternalCreation{}, errors.Errorf("metadata.name %q is not a valid stage name; set spec.forProvider.name", name)
	}
	body := map[string]any{"name": name, "stage_type": mr.Deref(p.StageType)}
	mr.Put(body, "cidr", p.CIDR)
	mr.Put(body, "prefix_length", p.PrefixLength)
	mr.Put(body, "description", p.Description)
	mr.PutMap(body, "labels", p.Labels)
	mr.Put(body, "deletion_protection", p.DeletionProtection)
	o, err := cloudipam.Send[cloudipam.Stage](ctx, e.c, http.MethodPost, cloudipam.Path("/v1/blocks/%s/stages", *p.BlockID), body, 0)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot create stage")
	}
	meta.SetExternalName(cr, o.ID)
	return managed.ExternalCreation{}, nil
}

func (e *stageExternal) Update(ctx context.Context, cr *v1alpha1.Stage) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, errors.Wrap(mr.Patch(ctx, e.c, cr, stagePath, stageDiff(cr), cr.Status.AtProvider.Revision), "cannot update stage")
}

func (e *stageExternal) Delete(ctx context.Context, cr *v1alpha1.Stage) (managed.ExternalDelete, error) {
	err := mr.Delete(ctx, e.c, cr, stagePath, cr.Status.AtProvider.Revision, mr.Deref(cr.Spec.ForProvider.RecursiveDelete))
	return managed.ExternalDelete{}, errors.Wrap(err, "cannot delete stage")
}
