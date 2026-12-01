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

// Package apis contains the Kubernetes API of the cloud-ipam provider.
package apis

import (
	"k8s.io/apimachinery/pkg/runtime"

	adminv1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/admin/v1alpha1"
	catalogv1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/catalog/v1alpha1"
	iamv1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/iam/v1alpha1"
	ipamv1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/ipam/v1alpha1"
	cloudipamv1alpha1 "github.com/Nevana/provider-cloud-ipam/apis/v1alpha1"
)

// AddToSchemes may be used to add all resources defined in the project to a Scheme.
var AddToSchemes = runtime.SchemeBuilder{
	cloudipamv1alpha1.SchemeBuilder.AddToScheme,
	ipamv1alpha1.SchemeBuilder.AddToScheme,
	catalogv1alpha1.SchemeBuilder.AddToScheme,
	iamv1alpha1.SchemeBuilder.AddToScheme,
	adminv1alpha1.SchemeBuilder.AddToScheme,
}

// AddToScheme adds all resources to the Scheme.
func AddToScheme(s *runtime.Scheme) error {
	return AddToSchemes.AddToScheme(s)
}
