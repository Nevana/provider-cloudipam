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

package v1alpha1

import (
	"strings"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reference"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
)

// RoleID extracts the id of a Role, roles/custom.<name>, from its external
// name. It is empty until the role exists.
func RoleID() reference.ExtractValueFn {
	return func(mg resource.Managed) string {
		r, ok := mg.(*Role)
		if !ok || r.Status.AtProvider.ID == "" {
			return ""
		}
		return "roles/custom." + strings.TrimPrefix(strings.TrimPrefix(meta.GetExternalName(r), "roles/"), "custom.")
	}
}
