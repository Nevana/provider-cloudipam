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

// Package mr holds what every managed resource controller of this provider
// shares: the setup with all crossplane-runtime options, and the connector
// that turns a ProviderConfig or ClusterProviderConfig into an API client.
package mr

import (
	"context"
	"fmt"
	"strings"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/event"
	"github.com/crossplane/crossplane-runtime/v2/pkg/feature"
	"github.com/crossplane/crossplane-runtime/v2/pkg/ratelimiter"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/crossplane-runtime/v2/pkg/statemetrics"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apisv1alpha1 "github.com/Nevana/provider-cloudipam/apis/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/version"
)

// Options are the controller options plus the shared client cache.
type Options struct {
	controller.Options
	Clients *cloudipam.Cache
}

// Kind describes one managed resource kind and how to reconcile it.
type Kind[T resource.ModernManaged] struct {
	GVK       schema.GroupVersionKind
	GroupKind string
	Object    T
	List      resource.ManagedList
	// External builds the external client of one reconcile.
	External func(c *cloudipam.Client) managed.TypedExternalClient[T]
	// ExternalNameIsName makes metadata.name the default external name
	// (catalog slugs, role names, identity provider ids). Otherwise the
	// server assigns the external name (a UUID) on create.
	ExternalNameIsName bool
	// Deterministic is true when an object can be found again by its natural
	// key after an interrupted create, so a create that may not have
	// completed is safe to retry.
	Deterministic bool
	// Parent is the field with the id of the parent, nil when there is none.
	Parent *ParentField[T]
}

// SetupGated registers the controller to start once its CRD is installed
// (safe-start).
func SetupGated[T resource.ModernManaged](mgr ctrl.Manager, o Options, k Kind[T]) error {
	o.Gate.Register(func() {
		if err := Setup(mgr, o, k); err != nil {
			panic(errors.Wrapf(err, "cannot set up the %s controller", k.GroupKind))
		}
	}, k.GVK)
	return nil
}

// Setup adds a controller that reconciles managed resources of kind k.
func Setup[T resource.ModernManaged](mgr ctrl.Manager, o Options, k Kind[T]) error {
	name := managed.ControllerName(k.GroupKind)
	opts := []managed.ReconcilerOption{
		managed.WithTypedExternalConnector[T](&Connector[T]{
			Kube:     mgr.GetClient(),
			Usage:    resource.NewProviderConfigUsageTracker(mgr.GetClient(), &apisv1alpha1.ProviderConfigUsage{}),
			Clients:  o.Clients,
			External: k.External,
			Parent:   k.Parent,
		}),
		managed.WithLogger(o.Logger.WithValues("controller", name)),
		managed.WithPollInterval(o.PollInterval),
		managed.WithRecorder(event.NewAPIRecorder(mgr.GetEventRecorderFor(name))), //nolint:staticcheck // crossplane-runtime still takes the old recorder
		managed.WithDeterministicExternalName(k.Deterministic),
	}
	if !k.ExternalNameIsName {
		opts = append(opts, managed.WithInitializers()) // the server assigns the id
	}
	if o.Features.Enabled(feature.EnableBetaManagementPolicies) {
		opts = append(opts, managed.WithManagementPolicies())
	}
	if o.Features.Enabled(feature.EnableAlphaChangeLogs) && o.ChangeLogOptions != nil {
		opts = append(opts, managed.WithChangeLogger(o.ChangeLogOptions.ChangeLogger))
	}
	if o.MetricOptions != nil {
		opts = append(opts, managed.WithMetricRecorder(o.MetricOptions.MRMetrics))
		if o.MetricOptions.MRStateMetrics != nil {
			rec := statemetrics.NewMRStateRecorder(mgr.GetClient(), o.Logger, o.MetricOptions.MRStateMetrics, k.List,
				o.MetricOptions.PollStateMetricInterval)
			if err := mgr.Add(rec); err != nil {
				return errors.Wrapf(err, "cannot register the state metrics recorder of %s", k.GroupKind)
			}
		}
	}
	r := managed.NewReconciler(mgr, resource.ManagedKind(k.GVK), opts...)
	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		WithOptions(o.ForControllerRuntime()).
		WithEventFilter(resource.DesiredStateChanged()).
		For(k.Object).
		Complete(ratelimiter.NewReconciler(name, r, o.GlobalRateLimiter))
}

// Connector produces an external client from the managed resource's
// ProviderConfig or ClusterProviderConfig.
type Connector[T resource.ModernManaged] struct {
	Kube     client.Client
	Usage    *resource.ProviderConfigUsageTracker
	Clients  *cloudipam.Cache
	External func(c *cloudipam.Client) managed.TypedExternalClient[T]
	Parent   *ParentField[T]
}

// Connect tracks the config usage, reads the config and its Secrets and
// returns an external client backed by a cached API client.
func (c *Connector[T]) Connect(ctx context.Context, mg T) (managed.TypedExternalClient[T], error) {
	if err := c.Usage.Track(ctx, mg); err != nil {
		return nil, errors.Wrap(err, "cannot track ProviderConfig usage")
	}
	cfg, err := ResolveConfig(ctx, c.Kube, mg.GetNamespace(), mg.GetProviderConfigReference())
	if err != nil {
		return nil, err
	}
	api, err := c.Clients.Get(ctx, cfg)
	if err != nil {
		return nil, errors.Wrap(err, "cannot connect to cloudipam")
	}
	return &guard[T]{TypedExternalClient: c.External(api), moved: movedTo(ctx, c.Kube, mg, c.Parent)}, nil
}

// ResolveConfig reads the referenced config and its Secrets. A namespaced
// ProviderConfig may only read Secrets in its own namespace.
func ResolveConfig(ctx context.Context, kube client.Client, namespace string, ref *xpv2.ProviderConfigReference) (cloudipam.Config, error) {
	if ref == nil {
		return cloudipam.Config{}, errors.New("spec.providerConfigRef is not set")
	}
	var spec apisv1alpha1.ProviderConfigSpec
	pcNamespace := ""
	switch ref.Kind {
	case apisv1alpha1.ProviderConfigKind:
		pc := &apisv1alpha1.ProviderConfig{}
		if err := kube.Get(ctx, types.NamespacedName{Namespace: namespace, Name: ref.Name}, pc); err != nil {
			return cloudipam.Config{}, errors.Wrap(err, "cannot get ProviderConfig")
		}
		spec, pcNamespace = pc.Spec, namespace
	case apisv1alpha1.ClusterProviderConfigKind, "":
		cpc := &apisv1alpha1.ClusterProviderConfig{}
		if err := kube.Get(ctx, types.NamespacedName{Name: ref.Name}, cpc); err != nil {
			return cloudipam.Config{}, errors.Wrap(err, "cannot get ClusterProviderConfig")
		}
		spec = cpc.Spec
	default:
		return cloudipam.Config{}, errors.Errorf("unsupported provider config kind %q", ref.Kind)
	}

	cd := spec.Credentials
	if pcNamespace != "" {
		if cd.Source != xpv2.CredentialsSourceSecret {
			return cloudipam.Config{}, errors.New("a namespaced ProviderConfig must read its token from a Secret")
		}
		if cd.SecretRef != nil {
			sel := *cd.SecretRef
			sel.Namespace = pcNamespace
			cd.SecretRef = &sel
		}
	}
	token, err := resource.CommonCredentialExtractor(ctx, cd.Source, kube, cd.CommonCredentialSelectors)
	if err != nil {
		return cloudipam.Config{}, errors.Wrap(err, "cannot read the API token")
	}
	cfg := cloudipam.Config{
		URL:        spec.URL,
		Token:      strings.TrimSpace(string(token)),
		Timeout:    cloudipam.DefaultTimeout,
		MaxRetries: cloudipam.DefaultMaxRetries,
		UserAgent:  fmt.Sprintf("provider-cloudipam/%s", version.Version),
	}
	if spec.RequestTimeout != nil {
		cfg.Timeout = spec.RequestTimeout.Duration
	}
	if spec.MaxRetries != nil {
		cfg.MaxRetries = int(*spec.MaxRetries)
	}
	if t := spec.TLS; t != nil {
		cfg.Insecure = t.InsecureSkipVerify
		if t.CACertSecretRef != nil {
			sel := *t.CACertSecretRef
			if pcNamespace != "" {
				sel.Namespace = pcNamespace
			}
			ca, err := resource.ExtractSecret(ctx, kube, xpv2.CommonCredentialSelectors{SecretRef: &sel})
			if err != nil {
				return cloudipam.Config{}, errors.Wrap(err, "cannot read the CA certificate")
			}
			cfg.CAPEM = ca
		}
	}
	return cfg, nil
}

// NopDisconnect is embedded by the external clients: they hold no connection
// of their own (the cached client pools connections).
type NopDisconnect struct{}

// Disconnect does nothing.
func (NopDisconnect) Disconnect(context.Context) error { return nil }
