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

package cloudipam_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam/fakeipam"
)

func newClient(t *testing.T, url string, retries int) *cloudipam.Client {
	t.Helper()
	c, err := cloudipam.New(cloudipam.Config{URL: url, Token: fakeipam.Token, MaxRetries: retries, UserAgent: "test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// flaky answers the first n requests with status, then 200 {}.
func flaky(n int32, status int, retryAfter string) (*httptest.Server, *atomic.Int32) {
	var calls atomic.Int32
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) <= n {
			if retryAfter != "" {
				w.Header().Set("Retry-After", retryAfter)
			}
			w.WriteHeader(status)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	})), &calls
}

func TestRetries(t *testing.T) {
	cases := []struct {
		name      string
		method    string
		status    int
		failures  int32
		retries   int
		wantCalls int32
		wantErr   bool
	}{
		{"GET 503 then success", http.MethodGet, 503, 2, 2, 3, false},
		{"GET 502 retried", http.MethodGet, 502, 1, 2, 2, false},
		{"POST 502 not retried", http.MethodPost, 502, 1, 2, 1, true},
		{"POST 429 retried", http.MethodPost, 429, 1, 2, 2, false},
		{"retries exhausted", http.MethodGet, 503, 5, 2, 3, true},
		{"no retries", http.MethodGet, 503, 1, 0, 1, true},
		{"400 never retried", http.MethodPatch, 400, 1, 2, 1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, calls := flaky(tc.failures, tc.status, "0")
			defer srv.Close()
			err := newClient(t, srv.URL, tc.retries).Do(context.Background(), tc.method, "/x", map[string]any{}, 0, nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if got := calls.Load(); got != tc.wantCalls {
				t.Fatalf("calls = %d, want %d", got, tc.wantCalls)
			}
		})
	}
}

func TestRetryAfterIsCapped(t *testing.T) {
	srv, _ := flaky(1, 429, "3600")
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := newClient(t, srv.URL, 1).Do(ctx, http.MethodGet, "/x", nil, 0, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the context deadline while waiting", err)
	}
}

func TestErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/404":
			w.WriteHeader(404)
		case "/412":
			w.WriteHeader(412)
		case "/409":
			w.WriteHeader(409)
			_, _ = w.Write([]byte(`{"code":"IN_USE","title":"in use","detail":"2 bindings"}`))
		default:
			w.WriteHeader(500)
			_, _ = w.Write([]byte(`not json`))
		}
	}))
	defer srv.Close()
	c := newClient(t, srv.URL, 0)
	ctx := context.Background()
	if err := c.Do(ctx, "GET", "/404", nil, 0, nil); !cloudipam.IsNotFound(err) {
		t.Errorf("404: %v", err)
	}
	if err := c.Do(ctx, "GET", "/412", nil, 0, nil); !errors.Is(err, cloudipam.ErrStale) {
		t.Errorf("412: %v", err)
	}
	err := c.Do(ctx, "GET", "/409", nil, 0, nil)
	if !cloudipam.IsConflict(err) || !strings.Contains(err.Error(), "IN_USE") || !strings.Contains(err.Error(), "2 bindings") {
		t.Errorf("409: %v", err)
	}
	if err := c.Do(ctx, "GET", "/500", nil, 0, nil); err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("500: %v", err)
	}
}

func TestProblemMessages(t *testing.T) {
	answer := ""
	status := 422
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	c := newClient(t, srv.URL, 0)
	message := func(code int, body string) string {
		status, answer = code, body
		return c.Do(context.Background(), "POST", "/x", map[string]any{}, 0, nil).Error()
	}
	const block = `{"kind":"secondary_range","id":"id-%d","name":"n%d","cidr":"10.%d.0.0/16","relation":"equal"}`
	many := make([]string, 12)
	for i := range many {
		many[i] = fmt.Sprintf(block, i, i, i)
	}
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{422, `{"code":"VALIDATION_FAILED","title":"Request failed validation","detail":"request failed validation","request_id":"r-1",
			"errors":[{"field":"tenant_id","message":"is required"},{"field":"issuer","message":"must be https"}]}`,
			"cloudipam: 422 VALIDATION_FAILED: Request failed validation; refused: issuer must be https; tenant_id is required"},
		{409, `{"code":"CIDR_OVERLAP","title":"Overlap","conflicts":[` + many[1] + "," + many[0] + `]}`,
			"cloudipam: 409 CIDR_OVERLAP: Overlap; in conflict with: secondary range n0 10.0.0.0/16 (id-0); secondary range n1 10.1.0.0/16 (id-1)"},
		{404, `{"code":"NOT_FOUND","title":"Resource not found","detail":"org o-1 not found"}`,
			"cloudipam: 404 NOT_FOUND: Resource not found: org o-1 not found"},
		{403, `{"title":"no access for ` + fakeipam.Token + `"}`, "cloudipam: 403: no access for (token)"},
		{500, `<html>`, "cloudipam: 500: Internal Server Error"},
	} {
		if got := message(tc.status, tc.body); got != tc.want {
			t.Errorf("got  %s\nwant %s", got, tc.want)
		}
	}
	if got := message(409, `{"conflicts":[`+strings.Join(many, ",")+`]}`); !strings.HasSuffix(got, " and 2 more") {
		t.Errorf("a long list is not cut: %s", got)
	}
	status = 404
	if err := c.Do(context.Background(), "GET", "/x", nil, 0, nil); !cloudipam.IsNotFound(err) || cloudipam.IsConflict(err) {
		t.Errorf("404 = %v", err)
	}
}

func TestRedirectsAreErrors(t *testing.T) {
	var reached atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	defer target.Close()
	for _, status := range []int{301, 302, 303, 307, 308} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			http.Redirect(w, r, target.URL+"/ipam"+r.URL.Path+"?secret=1", status)
		}))
		for _, method := range []string{"GET", "POST", "PATCH", "DELETE"} {
			calls.Store(0)
			err := newClient(t, srv.URL, 2).Do(context.Background(), method, "/v1/orgs?limit=1", map[string]any{}, 0, nil)
			if err == nil || !strings.Contains(err.Error(), "redirects to "+target.URL+"/ipam:") || strings.Contains(err.Error(), "secret") {
				t.Errorf("%s %d: %v", method, status, err)
			}
			if calls.Load() != 1 {
				t.Errorf("%s %d: sent %d times", method, status, calls.Load())
			}
		}
		srv.Close()
	}
	if reached.Load() != 0 {
		t.Error("a request reached the target of the redirect")
	}
}

func TestHeaders(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(204)
	}))
	defer srv.Close()
	if err := newClient(t, srv.URL, 0).Do(context.Background(), "PATCH", "/x", map[string]any{"a": 1}, 7, nil); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"Authorization": "Bearer " + fakeipam.Token, "If-Match": `"7"`,
		"Content-Type": "application/json", "User-Agent": "test"} {
		if got.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, got.Get(k), want)
		}
	}
}

func TestListPages(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	f.PageSize = 2
	for i := range 5 {
		f.Put("org", map[string]any{"name": fmt.Sprintf("org%d", i)})
	}
	names := map[string]bool{}
	err := cloudipam.Each(context.Background(), newClient(t, f.URL, 0), "/v1/orgs", nil, func(o *cloudipam.Org) error {
		names[o.Name] = true
		return nil
	})
	if err != nil || len(names) != 5 {
		t.Fatalf("orgs = %v, err = %v", names, err)
	}
	if n := f.Count("GET", "^/v1/orgs$"); n != 3 {
		t.Errorf("pages read = %d, want 3", n)
	}
}

func TestNewValidates(t *testing.T) {
	for _, cfg := range []cloudipam.Config{
		{URL: "ftp://x", Token: "t"},
		{URL: "https://", Token: "t"},
		{URL: "https://x", Token: " "},
		{URL: "https://x", Token: "t", Insecure: true, CAPEM: []byte("x")},
		{URL: "https://x", Token: "t", CAPEM: []byte("not a pem")},
	} {
		if _, err := cloudipam.New(cfg, nil); err == nil {
			t.Errorf("New(%+v) succeeded", cfg)
		}
	}
}

func TestCheckServer(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	ctx := context.Background()
	if err := cloudipam.CheckServer(ctx, newClient(t, f.URL, 0)); err != nil {
		t.Fatalf("dev server: %v", err)
	}
	f.Version = "0.0.9"
	if err := cloudipam.CheckServer(ctx, newClient(t, f.URL, 0)); err == nil || !strings.Contains(err.Error(), "older") {
		t.Errorf("old server: %v", err)
	}
	f.Version = "v1.2.3-rc.1"
	if err := cloudipam.CheckServer(ctx, newClient(t, f.URL, 0)); err != nil {
		t.Errorf("new server: %v", err)
	}
	bad, _ := cloudipam.New(cloudipam.Config{URL: f.URL, Token: "wrong"}, nil)
	if err := cloudipam.CheckServer(ctx, bad); err == nil || !strings.Contains(err.Error(), "token") {
		t.Errorf("bad token: %v", err)
	}
}

func TestCacheChecksOnce(t *testing.T) {
	f := fakeipam.New()
	defer f.Close()
	k := cloudipam.NewCache(nil, time.Hour)
	cfg := cloudipam.Config{URL: f.URL, Token: fakeipam.Token}
	a, err := k.Get(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := k.Get(context.Background(), cfg)
	if a != b {
		t.Error("the cache returned a new client for the same config")
	}
	if n := f.Count("GET", "^/healthz$"); n != 1 {
		t.Errorf("health checks = %d, want 1", n)
	}
	if _, err := k.Get(context.Background(), cloudipam.Config{URL: f.URL, Token: "wrong"}); err == nil {
		t.Error("a rejected token was accepted")
	}
}
