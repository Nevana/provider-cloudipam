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

package mr

import (
	"context"
	"net/http"
	"slices"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
)

// Observe reads the object named by the external name from itemPath (a
// format with one %s). A 404 means "does not exist". Without an external name
// it calls find, which may look the object up by its name (nil find, or a nil
// result, means "does not exist"). An object found that way is only taken when
// this managed resource may have created it; found is then true and the caller
// must set the external name.
func Observe[T any](ctx context.Context, c *cloudipam.Client, mg resource.Managed, itemPath string,
	find func() (*T, error)) (obj *T, found bool, err error) {
	id := meta.GetExternalName(mg)
	if id != "" {
		o, err := cloudipam.Get[T](ctx, c, cloudipam.Path(itemPath, id))
		if cloudipam.IsNotFound(err) {
			return nil, false, nil
		}
		return o, false, err
	}
	if find == nil {
		return nil, false, nil
	}
	o, err := find()
	if err != nil || o == nil {
		return nil, false, err
	}
	switch {
	case mayBeOurs(mg):
		return o, true, nil
	case meta.WasDeleted(mg): // the other object stays
		return nil, false, nil
	}
	otherID := ""
	if i, ok := any(o).(cloudipam.Identified); ok {
		otherID = i.ExternalID()
	}
	return nil, false, errors.Errorf("an object with this name exists already; to manage it, set the annotation %s: %s",
		meta.AnnotationKeyExternalName, otherID)
}

// AnnotationUnconfirmed marks a managed resource whose create request got no
// usable answer. The object may exist, so it is looked up by name.
const AnnotationUnconfirmed = "cloudipam.dev/create-unconfirmed"

// mayBeOurs reports whether an object found by name can stem from this
// managed resource: its create was interrupted or not confirmed. Before every
// create the name was free. Reading an object by name is harmless, too.
func mayBeOurs(mg resource.Managed) bool {
	_, unconfirmed := mg.GetAnnotations()[AnnotationUnconfirmed]
	return unconfirmed || meta.ExternalCreateIncomplete(mg) || onlyReads(mg)
}

func onlyReads(mg resource.Managed) bool {
	p := mg.GetManagementPolicies()
	for _, a := range p {
		if a != xpv2.ManagementActionObserve && a != xpv2.ManagementActionLateInitialize {
			return false
		}
	}
	return len(p) > 0
}

// IsGone reports whether a 403 for an object means that it does not exist.
// The server answers 403 for missing objects unless the caller is a super
// admin. Grants are inherited: with permission on the parent, an existing
// object would be readable.
func IsGone(ctx context.Context, c *cloudipam.Client, err error, permission, parentKind, parentID string) bool {
	if !cloudipam.IsForbidden(err) || parentKind != "root" && parentID == "" {
		return false
	}
	parent := map[string]any{"kind": parentKind}
	if parentID != "" {
		parent["id"] = parentID
	}
	got, err := cloudipam.Send[struct {
		Permissions []string `json:"permissions"`
	}](ctx, c, http.MethodPost, "/v1/iam/test-permissions", map[string]any{"resource": parent, "permissions": []string{permission}}, 0)
	return err == nil && slices.Contains(got.Permissions, permission)
}

// Delete deletes the object named by the external name. revision > 0 is sent
// as If-Match. A 404 is success: the object is gone.
func Delete(ctx context.Context, c *cloudipam.Client, mg resource.Managed, itemPath string, revision int64, recursive bool) error {
	mg.SetConditions(xpv2.Deleting())
	p := cloudipam.Path(itemPath, meta.GetExternalName(mg))
	if recursive {
		p += "?recursive=true"
	}
	if err := c.Do(ctx, http.MethodDelete, p, nil, revision, nil); err != nil && !cloudipam.IsNotFound(err) {
		return err
	}
	return nil
}

// Patch sends the differing fields as a merge patch to the object named by
// the external name. revision > 0 is sent as If-Match; a 412 means the
// object changed since it was observed, and the next reconcile observes it
// again.
func Patch(ctx context.Context, c *cloudipam.Client, mg resource.Managed, itemPath string, d *Diff, revision int64) error {
	if d.UpToDate() {
		return nil
	}
	if d.blocked != "" {
		return errors.New(d.blocked)
	}
	return c.Do(ctx, http.MethodPatch, cloudipam.Path(itemPath, meta.GetExternalName(mg)), d.Body, revision, nil)
}
