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
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	v1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/controller/mr"
)

// Connection detail keys of a ServiceAccountToken.
const (
	ConnTokenKey = "token"
	ConnURLKey   = "url"
)

const (
	// AnnotationOrphansSince is the time of the first create whose answer got
	// lost. A token of the same name made since then has a secret nobody knows.
	AnnotationOrphansSince = "cloudipam.dev/token-orphans-since"
	// AnnotationPrevious is the id of the token that was renewed. It works until
	// it expires, or until the managed resource is deleted.
	AnnotationPrevious = "cloudipam.dev/previous-token"

	clockSkew = 10 * time.Second
	day       = 24 * time.Hour
)

type tokenExternal struct {
	mr.NopDisconnect
	c       *cloudipam.Client
	secrets client.Reader

	// What Observe found for Create, which follows in the same reconcile.
	revoke      []string  // tokens whose secret is lost
	renew       bool      // the current token stays until it expires
	orphanSince time.Time // zero when no create is in doubt
}

func tokensPath(sa string) string { return cloudipam.Path("/v1/iam/service-accounts/%s/tokens", sa) }

func (e *tokenExternal) Observe(ctx context.Context, cr *v1alpha1.ServiceAccountToken) (managed.ExternalObservation, error) {
	p := cr.Spec.ForProvider
	id, sa := meta.GetExternalName(cr), mr.Deref(p.ServiceAccountID)
	replace := !meta.WasDeleted(cr) && mayCreate(cr)
	if replace {
		e.orphanSince = orphansSince(cr)
	}
	if sa == "" || id == "" && e.orphanSince.IsZero() {
		return managed.ExternalObservation{}, nil
	}
	var found *cloudipam.Token
	err := cloudipam.Each(ctx, e.c, tokensPath(sa), nil, func(t *cloudipam.Token) error {
		if id != "" && t.ID == id {
			found = t
		} else if e.orphan(cr, t) {
			e.revoke = append(e.revoke, t.ID)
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
	if replace {
		if stays, err := e.stays(ctx, cr, found); err != nil || !stays {
			return managed.ExternalObservation{}, err
		}
	}
	cr.SetConditions(xpv2.Available())
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true}, nil
}

// orphan reports whether a create without an answer made this token.
func (e *tokenExternal) orphan(cr *v1alpha1.ServiceAccountToken, t *cloudipam.Token) bool {
	if e.orphanSince.IsZero() || t.Name != mr.Deref(cr.Spec.ForProvider.Name) || t.ID == cr.GetAnnotations()[AnnotationPrevious] {
		return false
	}
	made, err := time.Parse(time.RFC3339, t.CreatedAt)
	return err == nil && made.After(e.orphanSince.Add(-clockSkew))
}

// stays reports whether the token is neither lost nor due for renewal, and
// notes for Create what to do with it.
func (e *tokenExternal) stays(ctx context.Context, cr *v1alpha1.ServiceAccountToken, t *cloudipam.Token) (bool, error) {
	lost, err := e.secretLost(ctx, cr)
	if err != nil {
		return false, err
	}
	if lost {
		e.revoke = append(e.revoke, t.ID)
		return false, nil
	}
	days := cr.Spec.ForProvider.RenewBeforeDays
	expires, err := time.Parse(time.RFC3339, t.ExpiresAt)
	e.renew = err == nil && days != nil && time.Until(expires) < time.Duration(*days)*day
	return !e.renew, nil
}

// mayCreate reports whether the management policies allow to create.
func mayCreate(mg resource.Managed) bool {
	p := mg.GetManagementPolicies()
	for _, a := range p {
		if a == xpv2.ManagementActionAll || a == xpv2.ManagementActionCreate {
			return true
		}
	}
	return len(p) == 0
}

// orphansSince returns the time of the first create that may have left a token
// behind, or zero.
func orphansSince(cr *v1alpha1.ServiceAccountToken) time.Time {
	if t, err := time.Parse(time.RFC3339, cr.GetAnnotations()[AnnotationOrphansSince]); err == nil && t.After(meta.GetExternalCreateSucceeded(cr)) {
		return t
	}
	if meta.ExternalCreateIncomplete(cr) {
		return meta.GetExternalCreatePending(cr)
	}
	return time.Time{}
}

// secretLost reports whether the connection Secret lacks the token.
func (e *tokenExternal) secretLost(ctx context.Context, cr *v1alpha1.ServiceAccountToken) (bool, error) {
	ref := cr.GetWriteConnectionSecretToReference()
	if ref == nil { // made before the reference was required
		return false, nil
	}
	s := &corev1.Secret{}
	err := e.secrets.Get(ctx, client.ObjectKey{Namespace: cr.GetNamespace(), Name: ref.Name}, s)
	if client.IgnoreNotFound(err) != nil {
		return false, errors.Wrap(err, "cannot read the connection Secret")
	}
	return kerrors.IsNotFound(err) || len(s.Data[ConnTokenKey]) == 0, nil
}

func (e *tokenExternal) Create(ctx context.Context, cr *v1alpha1.ServiceAccountToken) (managed.ExternalCreation, error) {
	p := cr.Spec.ForProvider
	if p.ServiceAccountID == nil {
		return managed.ExternalCreation{}, errors.New("spec.forProvider.serviceAccountId is not resolved yet")
	}
	since := e.orphanSince
	if since.IsZero() {
		since = time.Now()
	}
	inDoubt := func() { // the reconciler saves the annotations also when Create fails
		meta.AddAnnotations(cr, map[string]string{AnnotationOrphansSince: since.UTC().Format(time.RFC3339)})
	}
	for _, id := range e.revoke {
		if err := e.revokeToken(ctx, cr, id); err != nil {
			if !e.orphanSince.IsZero() {
				inDoubt()
			}
			return managed.ExternalCreation{}, errors.Wrap(err, "cannot revoke the token whose secret is lost")
		}
	}
	body := map[string]any{"name": mr.Deref(p.Name)}
	mr.Put(body, "expires_in_days", p.ExpiresInDays)
	t, err := cloudipam.Send[cloudipam.Token](ctx, e.c, http.MethodPost, tokensPath(*p.ServiceAccountID), body, 0)
	if err != nil {
		if !refused(err) {
			inDoubt()
		}
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot create service account token")
	}
	meta.RemoveAnnotations(cr, AnnotationOrphansSince, AnnotationPrevious)
	if e.renew {
		meta.AddAnnotations(cr, map[string]string{AnnotationPrevious: meta.GetExternalName(cr)})
	}
	meta.SetExternalName(cr, t.ID)
	return managed.ExternalCreation{ConnectionDetails: managed.ConnectionDetails{
		ConnTokenKey: []byte(t.Secret),
		ConnURLKey:   []byte(e.c.URL()),
	}}, nil
}

// refused reports whether the server certainly did not do what was asked.
func refused(err error) bool {
	var a *cloudipam.APIError
	return cloudipam.IsNotFound(err) || stderrors.As(err, &a) && a.Status < http.StatusInternalServerError
}

// Update is never needed: a token is replaced, not changed.
func (e *tokenExternal) Update(context.Context, *v1alpha1.ServiceAccountToken) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, nil
}

func (e *tokenExternal) Delete(ctx context.Context, cr *v1alpha1.ServiceAccountToken) (managed.ExternalDelete, error) {
	cr.SetConditions(xpv2.Deleting())
	if id := cr.GetAnnotations()[AnnotationPrevious]; id != "" {
		if err := e.revokeToken(ctx, cr, id); err != nil {
			return managed.ExternalDelete{}, errors.Wrap(err, "cannot revoke the previous service account token")
		}
	}
	return managed.ExternalDelete{}, errors.Wrap(e.revokeToken(ctx, cr, meta.GetExternalName(cr)), "cannot revoke service account token")
}

func (e *tokenExternal) revokeToken(ctx context.Context, cr *v1alpha1.ServiceAccountToken, id string) error {
	err := e.c.Do(ctx, http.MethodDelete, cloudipam.Path("/v1/iam/service-accounts/%s/tokens/%s", mr.Deref(cr.Spec.ForProvider.ServiceAccountID), id), nil, 0, nil)
	if cloudipam.IsNotFound(err) {
		return nil
	}
	return err
}
