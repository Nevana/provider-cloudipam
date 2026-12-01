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

// Package v1alpha1 contains access control: roles, groups, service accounts, their tokens and identity providers.
// +kubebuilder:object:generate=true
// +groupName=iam.cloudipam.nevana.github.io
// +versionName=v1alpha1
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Package type metadata.
const (
	GroupName = "iam.cloudipam.nevana.github.io"
	Version   = "v1alpha1"
)

var (
	// SchemeGroupVersion is the group version used to register these objects.
	SchemeGroupVersion = schema.GroupVersion{Group: GroupName, Version: Version}

	// SchemeBuilder adds the Go types to the GroupVersionKind scheme.
	SchemeBuilder = &schemeBuilder{}
)

// schemeBuilder collects the types of this group version. It keeps the API
// package free of controller-runtime.
type schemeBuilder struct{ runtime.SchemeBuilder }

// Register adds objects to the group version.
func (b *schemeBuilder) Register(objs ...runtime.Object) {
	b.SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, objs...)
		metav1.AddToGroupVersion(s, SchemeGroupVersion)
		return nil
	})
}
