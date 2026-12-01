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

// Package controller registers all controllers of the provider.
package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/Nevana/provider-cloud-ipam/internal/controller/admin"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/catalog"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/config"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/iam"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/ipam"
	"github.com/Nevana/provider-cloud-ipam/internal/controller/mr"
)

// SetupGated adds all controllers to the manager. The managed resource
// controllers start once their CRD exists (safe-start), so the provider runs
// with only some of its CRDs installed.
func SetupGated(mgr ctrl.Manager, o mr.Options) error {
	if err := config.Setup(mgr, o.Options); err != nil {
		return err
	}
	for _, setup := range []func(ctrl.Manager, mr.Options) error{ipam.Setup, catalog.Setup, iam.Setup, admin.Setup} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}
