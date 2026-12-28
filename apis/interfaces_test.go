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

package apis

import (
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"

	adminv1alpha1 "github.com/Nevana/provider-cloudipam/apis/admin/v1alpha1"
	catalogv1alpha1 "github.com/Nevana/provider-cloudipam/apis/catalog/v1alpha1"
	iamv1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	ipamv1alpha1 "github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1"
	cloudipamv1alpha1 "github.com/Nevana/provider-cloudipam/apis/v1alpha1"
)

// The generated method sets make the types satisfy the crossplane-runtime interfaces. The checks live in a
// test so that angryjet can load the packages before the methods exist.
var (
	_ resource.ProviderConfig           = &cloudipamv1alpha1.ProviderConfig{}
	_ resource.ProviderConfig           = &cloudipamv1alpha1.ClusterProviderConfig{}
	_ resource.TypedProviderConfigUsage = &cloudipamv1alpha1.ProviderConfigUsage{}
	_ resource.ProviderConfigUsageList  = &cloudipamv1alpha1.ProviderConfigUsageList{}
	_ resource.ModernManaged            = &ipamv1alpha1.Org{}
	_ resource.ManagedList              = &ipamv1alpha1.OrgList{}
	_ resource.ModernManaged            = &ipamv1alpha1.Block{}
	_ resource.ManagedList              = &ipamv1alpha1.BlockList{}
	_ resource.ModernManaged            = &ipamv1alpha1.Stage{}
	_ resource.ManagedList              = &ipamv1alpha1.StageList{}
	_ resource.ModernManaged            = &ipamv1alpha1.Subnetwork{}
	_ resource.ManagedList              = &ipamv1alpha1.SubnetworkList{}
	_ resource.ModernManaged            = &ipamv1alpha1.SecondaryRange{}
	_ resource.ManagedList              = &ipamv1alpha1.SecondaryRangeList{}
	_ resource.ModernManaged            = &catalogv1alpha1.Hyperscaler{}
	_ resource.ManagedList              = &catalogv1alpha1.HyperscalerList{}
	_ resource.ModernManaged            = &catalogv1alpha1.StageType{}
	_ resource.ManagedList              = &catalogv1alpha1.StageTypeList{}
	_ resource.ModernManaged            = &catalogv1alpha1.SubnetType{}
	_ resource.ManagedList              = &catalogv1alpha1.SubnetTypeList{}
	_ resource.ModernManaged            = &iamv1alpha1.Role{}
	_ resource.ManagedList              = &iamv1alpha1.RoleList{}
	_ resource.ModernManaged            = &iamv1alpha1.Group{}
	_ resource.ManagedList              = &iamv1alpha1.GroupList{}
	_ resource.ModernManaged            = &iamv1alpha1.ServiceAccount{}
	_ resource.ManagedList              = &iamv1alpha1.ServiceAccountList{}
	_ resource.ModernManaged            = &iamv1alpha1.ServiceAccountToken{}
	_ resource.ManagedList              = &iamv1alpha1.ServiceAccountTokenList{}
	_ resource.ModernManaged            = &iamv1alpha1.IdentityProvider{}
	_ resource.ManagedList              = &iamv1alpha1.IdentityProviderList{}
	_ resource.ModernManaged            = &adminv1alpha1.Settings{}
	_ resource.ManagedList              = &adminv1alpha1.SettingsList{}
	_ resource.ModernManaged            = &adminv1alpha1.Webhook{}
	_ resource.ManagedList              = &adminv1alpha1.WebhookList{}
)
