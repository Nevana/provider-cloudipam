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

package iam

import (
	"context"
	stderrors "errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr"
)

const (
	policyPath     = "/v1/iam/policy"
	policyAttempts = 5
	getPolicy      = "ipam.iam.getPolicy"
	rootKind       = "root"
)

// policyLocks make changes to one node take turns: the server replaces the
// whole policy of a node and refuses a change based on an old one.
var policyLocks = keyedLocks{held: map[string]*keyedLock{}}

type keyedLocks struct {
	mu   sync.Mutex
	held map[string]*keyedLock
}

type keyedLock struct {
	ch    chan struct{}
	users int
}

// lock waits for the lock of key and returns the function that releases it.
func (l *keyedLocks) lock(ctx context.Context, key string) (func(), error) {
	l.mu.Lock()
	k := l.held[key]
	if k == nil {
		k = &keyedLock{ch: make(chan struct{}, 1)}
		l.held[key] = k
	}
	k.users++
	l.mu.Unlock()
	leave := func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if k.users--; k.users == 0 {
			delete(l.held, key)
		}
	}
	select {
	case k.ch <- struct{}{}:
		return func() { <-k.ch; leave() }, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}

// node is a level of the hierarchy, or the root without an id.
type node struct{ kind, id string }

func (n node) String() string {
	if n.id == "" {
		return n.kind
	}
	return n.kind + "/" + n.id
}

func (n node) resource() map[string]any {
	r := map[string]any{"kind": n.kind}
	if n.id != "" {
		r["id"] = n.id
	}
	return r
}

// grant is what an IAMMember asks for.
type grant struct {
	on     node
	role   string
	member cloudipam.Member
}

func grantOf(p v1alpha1.IAMMemberParameters) (grant, error) {
	g := grant{role: mr.Deref(p.Role)}
	if mr.Deref(p.Root) {
		g.on = node{kind: rootKind}
	}
	for _, n := range []struct {
		kind string
		id   *string
	}{{"org", p.OrgID}, {"block", p.BlockID}, {"stage", p.StageID}, {"subnetwork", p.SubnetworkID}} {
		if n.id != nil {
			g.on = node{n.kind, strings.ToLower(*n.id)}
		}
	}
	for _, m := range []struct {
		kind string
		id   *string
	}{{"serviceAccount", p.ServiceAccountID}, {"group", p.GroupID}, {"user", p.UserID}} {
		if m.id != nil {
			g.member = cloudipam.Member{Type: m.kind, ID: strings.ToLower(*m.id)}
		}
	}
	if g.on.kind == "" || g.role == "" || g.member.ID == "" {
		return g, errors.New("the node, the role or the member is not resolved yet")
	}
	return g, nil
}

func (g grant) in(p *cloudipam.Policy) bool {
	return slices.ContainsFunc(p.Bindings, func(b cloudipam.Binding) bool { return b.Role == g.role && slices.Contains(b.Members, g.member) })
}

// change returns the bindings with or without the grant, all others as they are.
func (g grant) change(old []cloudipam.Binding, add bool) []cloudipam.Binding {
	out := []cloudipam.Binding{}
	for _, b := range old {
		if b.Role == g.role {
			b.Members = slices.DeleteFunc(slices.Clone(b.Members), func(m cloudipam.Member) bool { return m == g.member })
			if add {
				b.Members, add = append(b.Members, g.member), false
			}
		}
		if len(b.Members) > 0 {
			out = append(out, b)
		}
	}
	if add {
		out = append(out, cloudipam.Binding{Role: g.role, Members: []cloudipam.Member{g.member}})
	}
	return out
}

type memberExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *memberExternal) policy(ctx context.Context, n node) (*cloudipam.Policy, error) {
	q := url.Values{"resource_kind": {n.kind}}
	if n.id != "" {
		q.Set("resource_id", n.id)
	}
	return cloudipam.Get[cloudipam.Policy](ctx, e.c, policyPath+"?"+q.Encode())
}

func (e *memberExternal) Observe(ctx context.Context, cr *v1alpha1.IAMMember) (managed.ExternalObservation, error) {
	g, err := grantOf(cr.Spec.ForProvider)
	if err != nil {
		if meta.WasDeleted(cr) { // never granted
			return managed.ExternalObservation{}, nil
		}
		return managed.ExternalObservation{}, err
	}
	p, err := e.policy(ctx, g.on)
	if err != nil {
		up, upID, _ := strings.Cut(cr.Status.AtProvider.Parent, "/")
		if meta.WasDeleted(cr) && (cloudipam.IsNotFound(err) || mr.IsGone(ctx, e.c, err, getPolicy, up, upID)) {
			return managed.ExternalObservation{}, nil // the grant went with the node
		}
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot read the access of the "+g.on.kind)
	}
	parent := cr.Status.AtProvider.Parent
	if parent == "" {
		parent = e.parent(ctx, g.on)
	}
	cr.Status.AtProvider = v1alpha1.IAMMemberObservation{Node: g.on.String(), Parent: parent, Role: g.role, Member: g.member.Type + "/" + g.member.ID}
	if !g.in(p) {
		return managed.ExternalObservation{}, nil
	}
	cr.SetConditions(xpv2.Available())
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true}, nil
}

// parent returns the node above n, or nothing when it cannot be read.
func (e *memberExternal) parent(ctx context.Context, n node) string {
	up := map[string]struct{ path, kind, field string }{
		"block": {"/v1/blocks/%s", "org", "org_id"}, "stage": {"/v1/stages/%s", "block", "block_id"},
		"subnetwork": {"/v1/subnetworks/%s", "stage", "stage_id"},
	}[n.kind]
	if up.path == "" {
		return rootKind
	}
	o, err := cloudipam.Get[map[string]any](ctx, e.c, cloudipam.Path(up.path, n.id))
	if err != nil {
		return ""
	}
	id, _ := (*o)[up.field].(string)
	return node{up.kind, id}.String()
}

// set adds or removes the grant and leaves all others alone. Somebody else may
// change the policy meanwhile, so it reads it again and retries.
func (e *memberExternal) set(ctx context.Context, cr *v1alpha1.IAMMember, add bool) error {
	g, err := grantOf(cr.Spec.ForProvider)
	if err != nil {
		return err
	}
	unlock, err := policyLocks.lock(ctx, e.c.URL()+" "+g.on.String())
	if err != nil {
		return err
	}
	defer unlock()
	for range policyAttempts {
		var p *cloudipam.Policy
		if p, err = e.policy(ctx, g.on); err != nil {
			return err
		}
		if g.in(p) == add {
			return nil
		}
		if p.Etag == "" { // the server would replace the policy unconditionally
			return errors.New("the server returned a policy without an etag")
		}
		err = e.c.Do(ctx, http.MethodPut, policyPath, map[string]any{"resource": g.on.resource(), "etag": p.Etag, "bindings": g.change(p.Bindings, add)}, 0, nil)
		if !stderrors.Is(err, cloudipam.ErrStale) {
			return err
		}
	}
	return err
}

func (e *memberExternal) Create(ctx context.Context, cr *v1alpha1.IAMMember) (managed.ExternalCreation, error) {
	return managed.ExternalCreation{}, errors.Wrap(e.set(ctx, cr, true), "cannot grant the role")
}

// Update is never needed: every parameter is immutable.
func (e *memberExternal) Update(context.Context, *v1alpha1.IAMMember) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, nil
}

func (e *memberExternal) Delete(ctx context.Context, cr *v1alpha1.IAMMember) (managed.ExternalDelete, error) {
	cr.SetConditions(xpv2.Deleting())
	err := e.set(ctx, cr, false)
	if cloudipam.IsNotFound(err) {
		err = nil
	}
	return managed.ExternalDelete{}, errors.Wrap(err, "cannot revoke the role")
}
