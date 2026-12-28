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
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/google/go-cmp/cmp"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/admin/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam/fakeipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr/mrtest"
)

func webhook(name string, p v1alpha1.WebhookParameters) *v1alpha1.Webhook {
	cr := &v1alpha1.Webhook{Spec: v1alpha1.WebhookSpec{ForProvider: p}}
	meta.SetExternalName(cr, name)
	return cr
}

func TestWebhook(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	// Made in the web UI, with a field that the provider does not know.
	other := map[string]any{"name": "ui", "kind": "teams", "url_env": "IPAM_WEBHOOK_UI", "secret_env": nil, "events": []any{}, "enabled": false, "new": "x"}
	f.Settings["webhooks"] = []any{map[string]any{"name": "ui", "kind": "teams", "url_env": "IPAM_WEBHOOK_UI", "secret_env": nil,
		"events": []any{}, "enabled": false, "new": "x", "status": map[string]any{"url_configured": true}}}
	e := &webhookExternal{c: mrtest.Client(t, f)}
	want := func(step string, target map[string]any) {
		t.Helper()
		l := []any{other}
		if target != nil {
			l = append(l, target)
		}
		if d := cmp.Diff(l, f.Settings["webhooks"]); d != "" {
			t.Errorf("%s: %s", step, d)
		}
	}

	cr := webhook("ops", v1alpha1.WebhookParameters{Kind: mrtest.Ptr("json"), URLEnv: mrtest.Ptr("IPAM_WEBHOOK_OPS"),
		SecretEnv: mrtest.Ptr("IPAM_WEBHOOK_OPS_SECRET"), Events: []string{"node.deleted", "alert.firing"}})
	if r := mrtest.Converge(t, e, cr); r.Creates != 1 || r.Updates != 0 {
		t.Errorf("%+v", r)
	}
	want("create", map[string]any{"name": "ops", "kind": "json", "url_env": "IPAM_WEBHOOK_OPS", "secret_env": "IPAM_WEBHOOK_OPS_SECRET",
		"events": []any{"alert.firing", "node.deleted"}, "enabled": true})

	p := &cr.Spec.ForProvider
	p.Kind, p.SecretEnv, p.Events, p.Enabled = mrtest.Ptr("slack"), mrtest.Ptr(""), []string{}, mrtest.Ptr(false)
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Errorf("%+v", r)
	}
	want("slack", map[string]any{"name": "ops", "kind": "slack", "url_env": "IPAM_WEBHOOK_OPS", "events": []any{}, "enabled": false})

	*p = v1alpha1.WebhookParameters{Kind: mrtest.Ptr("email"), Recipients: []string{"b@example.com", "a@example.com"}, Digest: mrtest.Ptr(true)}
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Errorf("%+v", r)
	}
	want("email", map[string]any{"name": "ops", "kind": "email", "recipients": []any{"a@example.com", "b@example.com"}, "digest": true,
		"events": []any{}, "enabled": false})

	// A change made elsewhere is undone.
	f.Settings["webhooks"].([]any)[1].(map[string]any)["digest"] = false
	if r := mrtest.Converge(t, e, cr); r.Updates != 1 {
		t.Errorf("%+v", r)
	}

	for range 2 { // gone already is fine
		if _, err := e.Delete(context.Background(), cr); err != nil {
			t.Fatal(err)
		}
	}
	want("delete", nil)

	ui := webhook("ui", v1alpha1.WebhookParameters{Kind: mrtest.Ptr("teams"), URLEnv: mrtest.Ptr("IPAM_WEBHOOK_UI")})
	if r := mrtest.Converge(t, e, ui); r.Creates != 0 || r.Updates != 0 {
		t.Errorf("an existing target was changed: %+v", r)
	}
}

func TestWebhooksAtOnce(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &webhookExternal{c: mrtest.Client(t, f)}
	s := &external{c: e.c}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			cr := webhook(fmt.Sprintf("t%02d", i), v1alpha1.WebhookParameters{Kind: mrtest.Ptr("slack"), URLEnv: mrtest.Ptr("IPAM_WEBHOOK_A")})
			if _, err := e.Create(context.Background(), cr); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Go(func() {
		cr := &v1alpha1.Settings{Spec: v1alpha1.SettingsSpec{ForProvider: v1alpha1.SettingsParameters{ProtectNewBlocks: mrtest.Ptr(true)}}}
		if _, err := s.Update(context.Background(), cr); err != nil {
			t.Error(err)
		}
	})
	wg.Wait()
	if n := len(f.Settings["webhooks"].([]any)); n != 20 || f.Settings["protect_new_blocks"] != true {
		t.Errorf("%d targets, protect_new_blocks = %v", n, f.Settings["protect_new_blocks"])
	}
}

func TestWebhooksThatCannotChange(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	e := &webhookExternal{c: mrtest.Client(t, f)}
	cr := webhook("ops", v1alpha1.WebhookParameters{Kind: mrtest.Ptr("slack"), URLEnv: mrtest.Ptr("IPAM_WEBHOOK_A")})
	f.Settings["managed_fields"] = []any{"webhooks"}
	if _, err := e.Create(context.Background(), cr); err == nil || !strings.Contains(err.Error(), "IPAM_MANAGED_SETTINGS") {
		t.Errorf("err = %v", err)
	}
	delete(f.Settings, "webhooks") // the token is no super admin
	if _, err := e.Observe(context.Background(), cr); err == nil || !strings.Contains(err.Error(), "super admin") {
		t.Errorf("err = %v", err)
	}
	if slices.ContainsFunc(f.Requests, func(r fakeipam.Request) bool { return r.Method == "PATCH" }) {
		t.Error("the settings were written")
	}
}
