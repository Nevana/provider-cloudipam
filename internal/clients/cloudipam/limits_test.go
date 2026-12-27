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
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
)

func answer(status int, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

func TestLimits(t *testing.T) {
	big := strings.Repeat("x", 9<<20)
	for name, tc := range map[string]struct {
		status  int
		body    string
		wantErr string // empty: accepted
	}{
		"large answer":     {200, `{"items":[{"name":"` + big[:7<<20] + `"}]}`, ""},
		"too large":        {200, `{"items":[{"name":"` + big + `"}]}`, "larger than 8 MiB"},
		"full page":        {200, `{"items":[` + strings.Repeat("{},", 999) + `{}]}`, ""},
		"too many objects": {200, `{"items":[` + strings.Repeat("{},", 1000) + `{}]}`, "more than 1000 objects"},
		"null items":       {200, `{"items":null}`, ""},
		"items no list":    {200, `{"items":{}}`, "not a list"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := answer(tc.status, tc.body)
			defer srv.Close()
			err := cloudipam.Each(context.Background(), newClient(t, srv.URL, 0), "/v1/orgs", nil, func(*cloudipam.Org) error { return nil })
			if (tc.wantErr == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestLongMessagesAreCut(t *testing.T) {
	srv := answer(400, `{"code":"X","title":"bad","detail":"`+strings.Repeat("ä", 100000)+`"}`)
	defer srv.Close()
	err := newClient(t, srv.URL, 0).Do(context.Background(), "GET", "/x", nil, 0, nil)
	if err == nil || len(err.Error()) > 3000 || !strings.Contains(err.Error(), "bad: ää") {
		t.Errorf("err has %d bytes", len(err.Error()))
	}
}

// A server that answers every page with a full body and another cursor must
// not make the memory grow with the number of pages.
func TestPagesAreNotKept(t *testing.T) {
	page := []byte(`{"next_cursor":"a","items":[{"name":"` + strings.Repeat("x", 2<<20) + `"}]}`)
	const pages = 20 // 40 MiB in total
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(page) }))
	defer srv.Close()
	n, stop := 0, errors.New("enough")
	var first, last uint64
	err := cloudipam.Each(context.Background(), newClient(t, srv.URL, 0), "/v1/orgs", nil, func(*cloudipam.Org) error {
		var m runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m)
		if last = m.HeapAlloc; n == 0 {
			first = last
		}
		if n++; n == pages {
			return stop
		}
		return nil
	})
	if !errors.Is(err, stop) {
		t.Fatalf("err = %v after %d pages", err, n)
	}
	if last > first+(10<<20) {
		t.Errorf("%d MiB in use after the first page, %d MiB after the last", first>>20, last>>20)
	}
}
