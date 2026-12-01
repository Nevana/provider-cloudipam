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

package mr

import (
	"context"
	"net/http"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/Nevana/provider-cloud-ipam/internal/clients/cloudipam"
)

// Observe reads the object named by the external name from itemPath (a
// format with one %s). Without an external name it calls find, which may
// look the object up by its natural key (nil find, or a nil result, means
// "does not exist"); found is then true and the caller must set the external
// name. A 404 means "does not exist".
func Observe[T any](ctx context.Context, c *cloudipam.Client, mg resource.Managed, itemPath string,
	find func() (*T, error)) (obj *T, found bool, err error) {
	id := meta.GetExternalName(mg)
	if id == "" {
		if find == nil {
			return nil, false, nil
		}
		o, err := find()
		return o, o != nil, err
	}
	o, err := cloudipam.Get[T](ctx, c, cloudipam.Path(itemPath, id))
	if cloudipam.IsNotFound(err) {
		return nil, false, nil
	}
	return o, false, err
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
	return c.Do(ctx, http.MethodPatch, cloudipam.Path(itemPath, meta.GetExternalName(mg)), d.Body, revision, nil)
}
