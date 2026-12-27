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
	"strconv"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	ctrl "sigs.k8s.io/controller-runtime"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr"
)

// Setup adds the controllers of the address hierarchy.
func Setup(mgr ctrl.Manager, o mr.Options) error {
	for _, s := range []func(ctrl.Manager, mr.Options) error{SetupOrg, SetupBlock, SetupStage, SetupSubnetwork, SetupSecondaryRange} {
		if err := s(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

func meta2(id string, m cloudipam.Meta) v1alpha1.Meta {
	return v1alpha1.Meta{ID: id, Revision: m.Revision, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt}
}

// observe reads a node. permission and parent tell a missing node from one that
// the token may not read.
func observe[T any](ctx context.Context, c *cloudipam.Client, mg resource.Managed, itemPath, permission, parentKind, parentID string,
	find func() (*T, error)) (*T, bool, error) {
	o, found, err := mr.Observe(ctx, c, mg, itemPath, find)
	if err != nil && mr.IsGone(ctx, c, err, permission, parentKind, parentID) {
		return nil, false, nil
	}
	return o, found, err
}

// parentOf prefers the observed parent over the one in the spec.
func parentOf(observed string, spec *string) string {
	if observed != "" {
		return observed
	}
	return mr.Deref(spec)
}

func capacity(c *cloudipam.Capacity) *v1alpha1.Capacity {
	if c == nil {
		return nil
	}
	return &v1alpha1.Capacity{Total: c.Total, Allocated: c.Allocated, Available: c.Available,
		Utilization: strconv.FormatFloat(c.Utilization, 'f', 4, 64), LargestFreePrefix: c.LargestFreePrefix}
}

// findChild looks a node up by name among the children of parentID.
func findChild[T any](ctx context.Context, c *cloudipam.Client, listFormat string, parentID, name *string, key func(*T) string) (*T, error) {
	if parentID == nil || name == nil {
		return nil, nil
	}
	return mr.FindByName(ctx, c, cloudipam.Path(listFormat, *parentID), *name, key)
}
