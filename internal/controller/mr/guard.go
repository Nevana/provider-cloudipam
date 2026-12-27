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
	"fmt"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
)

// guard adds to an external client what is the same for every kind: it
// remembers a create without an answer, and refuses a change of the parent.
type guard[T resource.ModernManaged] struct {
	managed.TypedExternalClient[T]
	moved error // the reference names another parent
}

func (g *guard[T]) Observe(ctx context.Context, mg T) (managed.ExternalObservation, error) {
	o, err := g.TypedExternalClient.Observe(ctx, mg)
	if err != nil || !o.ResourceExists {
		return o, err
	}
	if _, ok := mg.GetAnnotations()[AnnotationUnconfirmed]; ok {
		meta.RemoveAnnotations(mg, AnnotationUnconfirmed)
		o.ResourceLateInitialized = true // saves the managed resource
	}
	if g.moved != nil {
		o.ResourceUpToDate, o.Diff = false, g.moved.Error()
	}
	return o, nil
}

func (g *guard[T]) Create(ctx context.Context, mg T) (managed.ExternalCreation, error) {
	c, err := g.TypedExternalClient.Create(ctx, mg)
	if cloudipam.IsUnconfirmed(err) { // the reconciler saves the annotations also when Create fails
		meta.AddAnnotations(mg, map[string]string{AnnotationUnconfirmed: time.Now().UTC().Format(time.RFC3339)})
	}
	return c, err
}

func (g *guard[T]) Update(ctx context.Context, mg T) (managed.ExternalUpdate, error) {
	if g.moved != nil {
		return managed.ExternalUpdate{}, g.moved
	}
	return g.TypedExternalClient.Update(ctx, mg)
}

// ParentField is the field with the id of the parent.
type ParentField[T any] struct {
	Name string
	Of   func(T) **string
}

type referencer interface {
	ResolveReferences(ctx context.Context, c client.Reader) error
}

// movedTo reports a reference that names another parent than the id it was
// resolved to. References are resolved once, so such a change would otherwise
// have no effect. A reference that cannot be resolved now is no change.
func movedTo[T resource.ModernManaged](ctx context.Context, kube client.Reader, mg T, parent *ParentField[T]) error {
	if parent == nil || meta.WasDeleted(mg) || meta.GetExternalName(mg) == "" || *parent.Of(mg) == nil {
		return nil
	}
	c, ok := any(mg).(runtime.Object).DeepCopyObject().(T)
	if !ok {
		return nil
	}
	r, ok := any(c).(referencer)
	if !ok {
		return nil
	}
	*parent.Of(c) = nil
	if err := r.ResolveReferences(ctx, kube); err != nil {
		return nil //nolint:nilerr // the parent may be gone or not ready
	}
	was, now := *parent.Of(mg), *parent.Of(c)
	if now == nil || *now == *was {
		return nil
	}
	return errors.New(fmt.Sprintf("spec.forProvider.%sRef names another parent (%s) than the object has (%s); "+
		"the parent cannot change: delete the object and create it again", parent.Name, *now, *was))
}
