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

// Package iam reconciles access control objects (/v1/iam/...): roles, groups,
// service accounts, their tokens and identity providers. All of them need a
// super admin token.
package iam

import (
	"context"
	"net/http"
	"strings"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ctrl "sigs.k8s.io/controller-runtime"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr"
)

// Setup adds the IAM controllers.
func Setup(mgr ctrl.Manager, o mr.Options) error {
	for _, err := range []error{
		mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.Role]{
			GVK: v1alpha1.RoleGroupVersionKind, GroupKind: v1alpha1.RoleGroupKind,
			Object: &v1alpha1.Role{}, List: &v1alpha1.RoleList{}, ExternalNameIsName: true, Deterministic: true,
			External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.Role] { return &roleExternal{c: c} },
		}),
		mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.Group]{
			GVK: v1alpha1.GroupGroupVersionKind, GroupKind: v1alpha1.GroupGroupKind,
			Object: &v1alpha1.Group{}, List: &v1alpha1.GroupList{}, Deterministic: true,
			External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.Group] { return &groupExternal{c: c} },
		}),
		mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.ServiceAccount]{
			GVK: v1alpha1.ServiceAccountGroupVersionKind, GroupKind: v1alpha1.ServiceAccountGroupKind,
			Object: &v1alpha1.ServiceAccount{}, List: &v1alpha1.ServiceAccountList{}, Deterministic: true,
			External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.ServiceAccount] {
				return &saExternal{c: c}
			},
		}),
		mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.ServiceAccountToken]{
			GVK: v1alpha1.ServiceAccountTokenGroupVersionKind, GroupKind: v1alpha1.ServiceAccountTokenGroupKind,
			Object: &v1alpha1.ServiceAccountToken{}, List: &v1alpha1.ServiceAccountTokenList{},
			// The secret is only returned on create. A create that may not have completed is
			// not retried blindly: the reconciler stops and reports it instead.
			Deterministic: false,
			External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.ServiceAccountToken] {
				return &tokenExternal{c: c}
			},
		}),
		mr.SetupGated(mgr, o, mr.Kind[*v1alpha1.IdentityProvider]{
			GVK: v1alpha1.IdentityProviderGroupVersionKind, GroupKind: v1alpha1.IdentityProviderGroupKind,
			Object: &v1alpha1.IdentityProvider{}, List: &v1alpha1.IdentityProviderList{}, ExternalNameIsName: true, Deterministic: true,
			External: func(c *cloudipam.Client) managed.TypedExternalClient[*v1alpha1.IdentityProvider] {
				return &idpExternal{c: c}
			},
		}),
	} {
		if err != nil {
			return err
		}
	}
	return nil
}

// ── Role ───────────────────────────────────────────────────────────────────

// rolePath takes the external name: the role name, roles/custom.<name> or custom.<name>.
func rolePath(name string) string {
	name = strings.TrimPrefix(strings.TrimPrefix(name, "roles/"), "custom.")
	return cloudipam.Path("/v1/iam/roles/%s", "custom."+name)
}

func roleName(mgName string) string {
	return strings.TrimPrefix(strings.TrimPrefix(mgName, "roles/"), "custom.")
}

type roleExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *roleExternal) Observe(ctx context.Context, cr *v1alpha1.Role) (managed.ExternalObservation, error) {
	if meta.GetExternalName(cr) == "" {
		return managed.ExternalObservation{}, nil
	}
	o, err := cloudipam.Get[cloudipam.Role](ctx, e.c, rolePath(meta.GetExternalName(cr)))
	if cloudipam.IsNotFound(err) {
		return managed.ExternalObservation{}, nil
	}
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe role")
	}
	p := &cr.Spec.ForProvider
	cr.Status.AtProvider = v1alpha1.RoleObservation{ID: o.ID, Title: o.Title, Description: o.Description, Permissions: mr.SortedSet(o.Permissions)}
	li := mr.Any(mr.LateInitStr(&p.Title, o.Title), mr.LateInitStr(&p.Description, o.Description), mr.LateInitList(&p.Permissions, o.Permissions))
	cr.SetConditions(xpv2.Available())
	d := roleDiff(cr)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(), ResourceLateInitialized: li, Diff: d.String()}, nil
}

func roleDiff(cr *v1alpha1.Role) *mr.Diff {
	p, a := cr.Spec.ForProvider, cr.Status.AtProvider
	d := mr.NewDiff()
	d.Str("title", "title", p.Title, a.Title)
	d.Str("description", "description", p.Description, a.Description)
	d.Set("permissions", "permissions", p.Permissions, a.Permissions)
	return d
}

func (e *roleExternal) Create(ctx context.Context, cr *v1alpha1.Role) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	body := map[string]any{"name": roleName(meta.GetExternalName(cr)), "title": mr.Deref(p.Title), "permissions": mr.SortedSet(p.Permissions)}
	mr.Put(body, "description", p.Description)
	_, err := cloudipam.Send[cloudipam.Role](ctx, e.c, http.MethodPost, "/v1/iam/roles", body, 0)
	return managed.ExternalCreation{}, errors.Wrap(err, "cannot create role")
}

func (e *roleExternal) Update(ctx context.Context, cr *v1alpha1.Role) (managed.ExternalUpdate, error) {
	d := roleDiff(cr)
	if d.UpToDate() {
		return managed.ExternalUpdate{}, nil
	}
	err := e.c.Do(ctx, http.MethodPatch, rolePath(meta.GetExternalName(cr)), d.Body, 0, nil)
	return managed.ExternalUpdate{}, errors.Wrap(err, "cannot update role")
}

func (e *roleExternal) Delete(ctx context.Context, cr *v1alpha1.Role) (managed.ExternalDelete, error) {
	cr.SetConditions(xpv2.Deleting())
	err := e.c.Do(ctx, http.MethodDelete, rolePath(meta.GetExternalName(cr)), nil, 0, nil)
	if cloudipam.IsNotFound(err) {
		err = nil
	}
	return managed.ExternalDelete{}, errors.Wrap(err, "cannot delete role") // 409 while bindings use it
}

// ── Group ──────────────────────────────────────────────────────────────────

const groupPath = "/v1/iam/groups/%s"

type groupExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *groupExternal) Observe(ctx context.Context, cr *v1alpha1.Group) (managed.ExternalObservation, error) {
	p := &cr.Spec.ForProvider
	o, found, err := mr.Observe(ctx, e.c, cr, groupPath, func() (*cloudipam.Group, error) {
		if p.Name == nil {
			return nil, nil
		}
		g, err := mr.FindByName(ctx, e.c, "/v1/iam/groups", *p.Name, func(g *cloudipam.Group) string { return g.Name })
		if err != nil || g == nil {
			return g, err
		}
		return cloudipam.Get[cloudipam.Group](ctx, e.c, cloudipam.Path(groupPath, g.ID)) // the list may omit members
	})
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe group")
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	if found {
		meta.SetExternalName(cr, o.ID)
	}
	cr.Status.AtProvider = v1alpha1.GroupObservation{ID: o.ID, Name: o.Name, DisplayName: o.DisplayName, Description: o.Description,
		Members: mr.SortedSet(o.ManualMembers())}
	li := mr.Any(mr.LateInitStr(&p.Name, o.Name), mr.LateInitStr(&p.DisplayName, o.DisplayName), mr.LateInitStr(&p.Description, o.Description))
	cr.SetConditions(xpv2.Available())
	d := groupDiff(cr)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(), ResourceLateInitialized: li || found, Diff: d.String()}, nil
}

func groupDiff(cr *v1alpha1.Group) *mr.Diff {
	p, a := cr.Spec.ForProvider, cr.Status.AtProvider
	d := mr.NewDiff()
	d.Str("name", "name", p.Name, a.Name)
	d.Str("displayName", "display_name", p.DisplayName, a.DisplayName)
	d.Str("description", "description", p.Description, a.Description)
	d.Set("members", "members", p.Members, a.Members)
	return d
}

func (e *groupExternal) Create(ctx context.Context, cr *v1alpha1.Group) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	body := map[string]any{"name": mr.Deref(p.Name)}
	mr.Put(body, "display_name", p.DisplayName)
	mr.Put(body, "description", p.Description)
	if p.Members != nil {
		body["members"] = mr.SortedSet(p.Members)
	}
	o, err := cloudipam.Send[cloudipam.Group](ctx, e.c, http.MethodPost, "/v1/iam/groups", body, 0)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot create group")
	}
	meta.SetExternalName(cr, o.ID)
	return managed.ExternalCreation{}, nil
}

func (e *groupExternal) Update(ctx context.Context, cr *v1alpha1.Group) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, errors.Wrap(mr.Patch(ctx, e.c, cr, groupPath, groupDiff(cr), 0), "cannot update group")
}

func (e *groupExternal) Delete(ctx context.Context, cr *v1alpha1.Group) (managed.ExternalDelete, error) {
	return managed.ExternalDelete{}, errors.Wrap(mr.Delete(ctx, e.c, cr, groupPath, 0, false), "cannot delete group")
}

// ── ServiceAccount ─────────────────────────────────────────────────────────

const saPath = "/v1/iam/service-accounts/%s"

type saExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *saExternal) Observe(ctx context.Context, cr *v1alpha1.ServiceAccount) (managed.ExternalObservation, error) {
	p := &cr.Spec.ForProvider
	o, found, err := mr.Observe(ctx, e.c, cr, saPath, func() (*cloudipam.ServiceAccount, error) {
		if p.Name == nil {
			return nil, nil
		}
		return mr.FindByName(ctx, e.c, "/v1/iam/service-accounts", *p.Name, func(s *cloudipam.ServiceAccount) string { return s.Name })
	})
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe service account")
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	if found {
		meta.SetExternalName(cr, o.ID)
	}
	cr.Status.AtProvider = v1alpha1.ServiceAccountObservation{ID: o.ID, Name: o.Name, Disabled: o.Disabled, Managed: o.Managed, Revision: o.Revision}
	li := mr.Any(mr.LateInitStr(&p.Name, o.Name), mr.LateInitBool(&p.Disabled, o.Disabled))
	cr.SetConditions(xpv2.Available())
	d := mr.NewDiff()
	d.Bool("disabled", "disabled", p.Disabled, o.Disabled)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(), ResourceLateInitialized: li || found, Diff: d.String()}, nil
}

func (e *saExternal) Create(ctx context.Context, cr *v1alpha1.ServiceAccount) (managed.ExternalCreation, error) {
	o, err := cloudipam.Send[cloudipam.ServiceAccount](ctx, e.c, http.MethodPost, "/v1/iam/service-accounts",
		map[string]any{"name": mr.Deref(cr.Spec.ForProvider.Name)}, 0)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot create service account")
	}
	meta.SetExternalName(cr, o.ID)
	return managed.ExternalCreation{}, nil // a disabled account is created enabled; the next reconcile disables it
}

func (e *saExternal) Update(ctx context.Context, cr *v1alpha1.ServiceAccount) (managed.ExternalUpdate, error) {
	d := mr.NewDiff()
	d.Bool("disabled", "disabled", cr.Spec.ForProvider.Disabled, cr.Status.AtProvider.Disabled)
	return managed.ExternalUpdate{}, errors.Wrap(mr.Patch(ctx, e.c, cr, saPath, d, cr.Status.AtProvider.Revision), "cannot update service account")
}

func (e *saExternal) Delete(ctx context.Context, cr *v1alpha1.ServiceAccount) (managed.ExternalDelete, error) {
	return managed.ExternalDelete{}, errors.Wrap(mr.Delete(ctx, e.c, cr, saPath, 0, false), "cannot delete service account")
}

// ── ServiceAccountToken ────────────────────────────────────────────────────

// Connection detail keys of a ServiceAccountToken.
const (
	ConnTokenKey = "token"
	ConnURLKey   = "url"
)

type tokenExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func tokensPath(sa string) string { return cloudipam.Path("/v1/iam/service-accounts/%s/tokens", sa) }

func (e *tokenExternal) Observe(ctx context.Context, cr *v1alpha1.ServiceAccountToken) (managed.ExternalObservation, error) {
	id, sa := meta.GetExternalName(cr), mr.Deref(cr.Spec.ForProvider.ServiceAccountID)
	if id == "" || sa == "" {
		return managed.ExternalObservation{}, nil
	}
	var found *cloudipam.Token
	err := cloudipam.Each(ctx, e.c, tokensPath(sa), nil, func(t *cloudipam.Token) error {
		if t.ID == id {
			found = t
		}
		return nil
	})
	if cloudipam.IsNotFound(err) { // the service account is gone
		return managed.ExternalObservation{}, nil
	}
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe service account token")
	}
	if found == nil { // expired or revoked: create a new one
		return managed.ExternalObservation{}, nil
	}
	cr.Status.AtProvider = v1alpha1.ServiceAccountTokenObservation{ID: found.ID, ServiceAccountID: sa, Name: found.Name, ExpiresAt: found.ExpiresAt}
	cr.SetConditions(xpv2.Available())
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true}, nil
}

func (e *tokenExternal) Create(ctx context.Context, cr *v1alpha1.ServiceAccountToken) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	if p.ServiceAccountID == nil {
		return managed.ExternalCreation{}, errors.New("spec.forProvider.serviceAccountId is not resolved yet")
	}
	body := map[string]any{"name": mr.Deref(p.Name)}
	mr.Put(body, "expires_in_days", p.ExpiresInDays)
	t, err := cloudipam.Send[cloudipam.Token](ctx, e.c, http.MethodPost, tokensPath(*p.ServiceAccountID), body, 0)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot create service account token")
	}
	meta.SetExternalName(cr, t.ID)
	return managed.ExternalCreation{ConnectionDetails: managed.ConnectionDetails{
		ConnTokenKey: []byte(t.Secret),
		ConnURLKey:   []byte(e.c.URL()),
	}}, nil
}

// Update is never needed: every parameter is immutable.
func (e *tokenExternal) Update(context.Context, *v1alpha1.ServiceAccountToken) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, nil
}

func (e *tokenExternal) Delete(ctx context.Context, cr *v1alpha1.ServiceAccountToken) (managed.ExternalDelete, error) {
	cr.SetConditions(xpv2.Deleting())
	p := cloudipam.Path("/v1/iam/service-accounts/%s/tokens/%s", mr.Deref(cr.Spec.ForProvider.ServiceAccountID), meta.GetExternalName(cr))
	err := e.c.Do(ctx, http.MethodDelete, p, nil, 0, nil)
	if cloudipam.IsNotFound(err) {
		err = nil
	}
	return managed.ExternalDelete{}, errors.Wrap(err, "cannot revoke service account token")
}

// ── IdentityProvider ───────────────────────────────────────────────────────

const idpPath = "/v1/iam/identity-providers/%s"

type idpExternal struct {
	mr.NopDisconnect
	c *cloudipam.Client
}

func (e *idpExternal) Observe(ctx context.Context, cr *v1alpha1.IdentityProvider) (managed.ExternalObservation, error) {
	o, _, err := mr.Observe[cloudipam.IdentityProvider](ctx, e.c, cr, idpPath, nil)
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot observe identity provider")
	}
	if o == nil {
		return managed.ExternalObservation{}, nil
	}
	p := &cr.Spec.ForProvider
	cr.Status.AtProvider = v1alpha1.IdentityProviderObservation{ID: o.ID, Kind: o.Kind, DisplayName: o.DisplayName, Issuer: o.Issuer,
		ClientID: o.ClientID, ClientSecretEnv: o.ClientSecretEnv, TenantID: o.TenantID, AllowedDomains: mr.SortedSet(o.AllowedDomains),
		GroupsClaim: o.GroupsClaim, AutoProvision: o.AutoProvision, Enabled: o.Enabled, SecretConfigured: o.SecretConfigured,
		RedirectURI: o.RedirectURI, Revision: o.Revision}
	li := mr.Any(mr.LateInitStr(&p.Kind, o.Kind), mr.LateInitStr(&p.DisplayName, o.DisplayName), mr.LateInitStr(&p.Issuer, o.Issuer),
		mr.LateInitStr(&p.ClientID, o.ClientID), mr.LateInitStr(&p.ClientSecretEnv, o.ClientSecretEnv), mr.LateInitStr(&p.TenantID, o.TenantID),
		mr.LateInitList(&p.AllowedDomains, o.AllowedDomains), mr.LateInitStr(&p.GroupsClaim, o.GroupsClaim),
		mr.LateInitBool(&p.AutoProvision, o.AutoProvision), mr.LateInitBool(&p.Enabled, o.Enabled))
	cr.SetConditions(xpv2.Available())
	d := idpDiff(cr)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: d.UpToDate(), ResourceLateInitialized: li, Diff: d.String()}, nil
}

func idpDiff(cr *v1alpha1.IdentityProvider) *mr.Diff {
	p, a := cr.Spec.ForProvider, cr.Status.AtProvider
	d := mr.NewDiff()
	d.Str("displayName", "display_name", p.DisplayName, a.DisplayName)
	d.Str("issuer", "issuer", p.Issuer, a.Issuer)
	d.Str("clientId", "client_id", p.ClientID, a.ClientID)
	d.Str("clientSecretEnv", "client_secret_env", p.ClientSecretEnv, a.ClientSecretEnv)
	d.Str("tenantId", "tenant_id", p.TenantID, a.TenantID)
	d.Set("allowedDomains", "allowed_domains", p.AllowedDomains, a.AllowedDomains)
	d.Str("groupsClaim", "groups_claim", p.GroupsClaim, a.GroupsClaim)
	d.Bool("autoProvision", "auto_provision", p.AutoProvision, a.AutoProvision)
	d.Bool("enabled", "enabled", p.Enabled, a.Enabled)
	return d
}

func (e *idpExternal) Create(ctx context.Context, cr *v1alpha1.IdentityProvider) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	body := map[string]any{"id": meta.GetExternalName(cr), "kind": mr.Deref(p.Kind), "display_name": mr.Deref(p.DisplayName),
		"client_id": mr.Deref(p.ClientID), "client_secret_env": mr.Deref(p.ClientSecretEnv)}
	for k, v := range map[string]*string{"issuer": p.Issuer, "tenant_id": p.TenantID, "groups_claim": p.GroupsClaim} {
		mr.Put(body, k, v)
	}
	if p.AllowedDomains != nil {
		body["allowed_domains"] = mr.SortedSet(p.AllowedDomains)
	}
	mr.Put(body, "auto_provision", p.AutoProvision)
	mr.Put(body, "enabled", p.Enabled)
	_, err := cloudipam.Send[cloudipam.IdentityProvider](ctx, e.c, http.MethodPost, "/v1/iam/identity-providers", body, 0)
	return managed.ExternalCreation{}, errors.Wrap(err, "cannot create identity provider") // a 422 names the field, e.g. tenantId for entra
}

func (e *idpExternal) Update(ctx context.Context, cr *v1alpha1.IdentityProvider) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, errors.Wrap(mr.Patch(ctx, e.c, cr, idpPath, idpDiff(cr), cr.Status.AtProvider.Revision),
		"cannot update identity provider")
}

func (e *idpExternal) Delete(ctx context.Context, cr *v1alpha1.IdentityProvider) (managed.ExternalDelete, error) {
	return managed.ExternalDelete{}, errors.Wrap(mr.Delete(ctx, e.c, cr, idpPath, 0, false), "cannot delete identity provider")
}
