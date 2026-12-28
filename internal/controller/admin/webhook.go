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

package admin

import (
	"context"
	stderrors "errors"
	"net/http"
	"slices"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/admin/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr"
)

const (
	webhooksField   = "webhooks"
	webhookAttempts = 5
)

// settingsLocks make changes to the settings of one server take turns.
var settingsLocks mr.Locks

// webhookExternal manages one entry of the list webhooks in the settings. The
// server only replaces the whole list, so every change reads it, edits one
// entry and writes it back, guarded by the revision.
type webhookExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

type hook = map[string]any

func (e *webhookExternal) read(ctx context.Context) (settings map[string]any, hooks []hook, err error) {
	o, err := cloudipam.Get[map[string]any](ctx, e.c, "/v1/settings")
	if err != nil {
		return nil, nil, err
	}
	v, ok := (*o)[webhooksField]
	if !ok {
		return nil, nil, missing(webhooksField)
	}
	for _, h := range asList(v) {
		entry, ok := h.(hook)
		if !ok { // writing the list back would lose it
			return nil, nil, errors.New("the list of webhooks is not understood")
		}
		hooks = append(hooks, entry)
	}
	return *o, hooks, nil
}

func indexOf(hooks []hook, name string) int {
	return slices.IndexFunc(hooks, func(h hook) bool { return h["name"] == name })
}

func texts(v any) []string {
	l := asList(v)
	out := make([]string, 0, len(l))
	for _, t := range l {
		out = append(out, str(t))
	}
	return mr.SortedSet(out)
}

func isTrue(v any) bool {
	b, _ := v.(bool)
	return b
}

func (e *webhookExternal) Observe(ctx context.Context, cr *v1alpha1.Webhook) (managed.ExternalObservation, error) {
	_, hooks, err := e.read(ctx)
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe webhook")
	}
	i := indexOf(hooks, meta.GetExternalName(cr))
	if i < 0 {
		return managed.ExternalObservation{}, nil
	}
	h, p := hooks[i], &cr.Spec.ForProvider
	status, _ := h["status"].(map[string]any)
	cr.Status.AtProvider = v1alpha1.WebhookObservation{Name: str(h["name"]), Kind: str(h["kind"]), Enabled: isTrue(h["enabled"]),
		URLConfigured: isTrue(status["url_configured"]), SecretConfigured: isTrue(status["secret_configured"]), LastError: str(status["last_error"])}
	// Only what every kind has: the rest would get in the way of another kind.
	li := mr.Any(mr.LateInitList(&p.Events, texts(h["events"])), mr.LateInitBool(&p.Enabled, isTrue(h["enabled"])))
	cr.SetConditions(xpv2.Available())
	d := webhookDiff(p, h)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(), ResourceLateInitialized: li, Diff: d.String()}, nil
}

func webhookDiff(p *v1alpha1.WebhookParameters, h hook) *mr.Diff {
	d := mr.NewDiff()
	d.Str("kind", "kind", p.Kind, str(h["kind"]))
	d.Str("urlEnv", "url_env", p.URLEnv, str(h["url_env"]))
	d.Str("secretEnv", "secret_env", p.SecretEnv, str(h["secret_env"]))
	if d.Body["secret_env"] == "" {
		delete(d.Body, "secret_env")
		d.JSON("secretEnv", "secret_env", nil, true)
	}
	d.Set("recipients", "recipients", p.Recipients, texts(h["recipients"]))
	d.Bool("digest", "digest", p.Digest, isTrue(h["digest"]))
	d.Set("events", "events", p.Events, texts(h["events"]))
	d.Bool("enabled", "enabled", p.Enabled, isTrue(h["enabled"]))
	return d
}

// change edits the list. Somebody else may change the settings meanwhile, so
// it reads them again and retries. edit returns false when nothing is to do.
func (e *webhookExternal) change(ctx context.Context, edit func([]hook) ([]hook, bool)) error {
	unlock, err := settingsLocks.Lock(ctx, e.c.URL())
	if err != nil {
		return err
	}
	defer unlock()
	for range webhookAttempts {
		var o map[string]any
		var hooks []hook
		if o, hooks, err = e.read(ctx); err != nil {
			return err
		}
		next, ok := edit(hooks)
		if !ok {
			return nil
		}
		if slices.Contains(texts(o["managed_fields"]), webhooksField) {
			return errors.New("the deployment of the server sets its webhooks (IPAM_MANAGED_SETTINGS), so they cannot be changed here")
		}
		for _, h := range next {
			delete(h, "status") // read-only
		}
		err = e.c.Do(ctx, http.MethodPatch, "/v1/settings", map[string]any{webhooksField: next}, int64(num(o["revision"])), nil)
		if !stderrors.Is(err, cloudipam.ErrStale) {
			return err
		}
	}
	return err
}

// write adds the target or changes it, and leaves all others alone.
func (e *webhookExternal) write(ctx context.Context, cr *v1alpha1.Webhook) error {
	name, p := meta.GetExternalName(cr), &cr.Spec.ForProvider
	return e.change(ctx, func(hooks []hook) ([]hook, bool) {
		i := indexOf(hooks, name)
		if i < 0 {
			i = len(hooks)
			hooks = append(hooks, nil)
		} else if webhookDiff(p, hooks[i]).UpToDate() {
			return nil, false
		}
		if h := hooks[i]; h == nil || p.Kind != nil && h["kind"] != *p.Kind { // another kind has other fields
			hooks[i] = hook{"name": name, "events": []string{}, "enabled": true}
			if h != nil {
				hooks[i]["events"], hooks[i]["enabled"] = h["events"], h["enabled"]
			}
		}
		for k, v := range webhookDiff(p, hooks[i]).Body {
			hooks[i][k] = v
		}
		return hooks, true
	})
}

func (e *webhookExternal) Create(ctx context.Context, cr *v1alpha1.Webhook) (managed.ExternalCreation, error) {
	return managed.ExternalCreation{}, errors.Wrap(e.write(ctx, cr), "cannot create webhook")
}

func (e *webhookExternal) Update(ctx context.Context, cr *v1alpha1.Webhook) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, errors.Wrap(e.write(ctx, cr), "cannot update webhook")
}

func (e *webhookExternal) Delete(ctx context.Context, cr *v1alpha1.Webhook) (managed.ExternalDelete, error) {
	cr.SetConditions(xpv2.Deleting())
	err := e.change(ctx, func(hooks []hook) ([]hook, bool) {
		i := indexOf(hooks, meta.GetExternalName(cr))
		if i < 0 {
			return nil, false
		}
		return slices.Delete(hooks, i, i+1), true
	})
	return managed.ExternalDelete{}, errors.Wrap(err, "cannot delete webhook")
}
