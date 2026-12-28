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

// Package fakeipam is a small in-memory cloudipam for tests. It implements
// the endpoints the provider uses with the server's rules that matter to it:
// If-Match revisions, unique names among siblings, deletion protection and
// recursive delete, prefix_length allocation, paging and the token secret
// that is only returned on create. It records every request.
package fakeipam

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Token is the API token the fake accepts.
const Token = "ipam_t_test"

// Request is one recorded request.
type Request struct {
	Method, Path, Query, IfMatch string
	Body                         map[string]any
}

// Server is the fake. Lock Mu to read or change Objects directly.
type Server struct {
	*httptest.Server
	Mu       sync.Mutex
	Objects  map[string]map[string]map[string]any // by kind, then by id
	Settings map[string]any
	Requests []Request
	// PageSize > 0 splits lists into pages of this size.
	PageSize int
	// Fail, when set, may answer a request instead of the fake: it returns
	// the status to send, or 0 to handle the request normally.
	Fail func(r *http.Request) int
	// Permissions, when set, makes the caller no super admin: by node id
	// ("" is the root) it lists what test-permissions answers, and a missing
	// object gives a 403 instead of a 404.
	Permissions map[string][]string
	Version     string
	next        int
}

type kind struct {
	name       string
	coll, item *regexp.Regexp // coll captures the parent id, item the id (and parent for tokens)
	parent     string         // JSON field holding the parent id
	key        string         // field that is the id: "id" (server-assigned unless given) or "slug"
	revision   bool
	unique     string // field unique among siblings
	children   string // kind of the children, for delete
}

func re(s string) *regexp.Regexp { return regexp.MustCompile("^" + s + "$") }

var kinds = []kind{
	{name: "org", coll: re(`/v1/orgs`), item: re(`/v1/orgs/([^/]+)`), key: "id", revision: true, unique: "name", children: "block"},
	{name: "block", coll: re(`/v1/orgs/([^/]+)/blocks`), item: re(`/v1/blocks/([^/]+)`), parent: "org_id", key: "id", revision: true, unique: "name", children: "stage"},
	{name: "stage", coll: re(`/v1/blocks/([^/]+)/stages`), item: re(`/v1/stages/([^/]+)`), parent: "block_id", key: "id", revision: true, unique: "name", children: "subnetwork"},
	{name: "subnetwork", coll: re(`/v1/stages/([^/]+)/subnetworks`), item: re(`/v1/subnetworks/([^/]+)`), parent: "stage_id", key: "id", revision: true, unique: "name", children: "secondary_range"},
	{name: "secondary_range", coll: re(`/v1/subnetworks/([^/]+)/secondary-ranges`), item: re(`/v1/secondary-ranges/([^/]+)`), parent: "subnetwork_id", key: "id", revision: true, unique: "name"},
	{name: "hyperscaler", coll: re(`/v1/hyperscalers`), item: re(`/v1/hyperscalers/([^/]+)`), key: "slug", revision: true, unique: "slug"},
	{name: "stage_type", coll: re(`/v1/stage-types`), item: re(`/v1/stage-types/([^/]+)`), key: "slug", revision: true, unique: "slug"},
	{name: "subnet_type", coll: re(`/v1/subnet-types`), item: re(`/v1/subnet-types/([^/]+)`), key: "slug", revision: true, unique: "slug"},
	{name: "role", coll: re(`/v1/iam/roles`), item: re(`/v1/iam/roles/([^/]+)`), key: "id", unique: "id"},
	{name: "group", coll: re(`/v1/iam/groups`), item: re(`/v1/iam/groups/([^/]+)`), key: "id", unique: "name"},
	{name: "service_account", coll: re(`/v1/iam/service-accounts`), item: re(`/v1/iam/service-accounts/([^/]+)`), key: "id", revision: true, unique: "name"},
	{name: "token", coll: re(`/v1/iam/service-accounts/([^/]+)/tokens`), item: re(`/v1/iam/service-accounts/[^/]+/tokens/([^/]+)`), parent: "service_account_id", key: "id"},
	{name: "user", coll: re(`/v1/iam/users`), item: re(`/v1/iam/users/([^/]+)`), key: "id", revision: true, unique: "email"},
	{name: "identity_provider", coll: re(`/v1/iam/identity-providers`), item: re(`/v1/iam/identity-providers/([^/]+)`), key: "id", revision: true, unique: "id"},
}

func kindByName(n string) kind {
	for _, k := range kinds {
		if k.name == n {
			return k
		}
	}
	panic("unknown kind " + n)
}

// New starts the fake. Close it when done.
func New() *Server {
	f := &Server{Objects: map[string]map[string]map[string]any{}, Version: "dev", Settings: map[string]any{
		"revision": 1.0, "updated_at": "2026-01-01T00:00:00Z", "managed_fields": []any{},
		"utilization_warning_threshold": 0.8, "utilization_critical_threshold": 0.95, "alert_eval_interval_seconds": 60.0,
		"audit_retention_days": 0.0, "protect_new_blocks": false, "elastic_index": "ipam-audit",
		"alertmanager_url": nil, "elastic_url": nil, "elastic_api_key_env": nil, "splunk_hec_url": nil, "splunk_token_env": nil,
		"splunk_index": nil, "invite_valid_hours": 24.0, "dashboard_default_layout": nil, "webhooks": []any{},
	}}
	for _, k := range kinds {
		f.Objects[k.name] = map[string]map[string]any{}
	}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	return f
}

// Put stores an object directly and returns its id.
func (f *Server) Put(kindName string, obj map[string]any) string {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	k := kindByName(kindName)
	id, _ := obj[k.key].(string)
	if id == "" {
		f.next++
		id = fmt.Sprintf("%s-%04d", kindName, f.next)
		obj[k.key] = id
	}
	if k.revision {
		obj["revision"] = 1.0
	}
	f.Objects[k.name][id] = obj
	return id
}

// Get returns a copy of a stored object, or nil.
func (f *Server) Get(kindName, id string) map[string]any {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if o := f.Objects[kindName][id]; o != nil {
		return maps.Clone(o)
	}
	return nil
}

// Count returns the requests with this method whose path matches the regexp.
func (f *Server) Count(method, pathRE string) int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	r := regexp.MustCompile(pathRE)
	n := 0
	for _, q := range f.Requests {
		if q.Method == method && r.MatchString(q.Path) {
			n++
		}
	}
	return n
}

type problem struct {
	Code   string `json:"code,omitempty"`
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func (f *Server) serve(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Requests = append(f.Requests, Request{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("If-Match"), body})
	if f.Fail != nil {
		if code := f.Fail(r); code != 0 {
			reply(w, code, problem{Title: "injected failure"})
			return
		}
	}
	if r.URL.Path == "/healthz" {
		reply(w, 200, map[string]any{"status": "ok", "version": f.Version})
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+Token {
		reply(w, 401, problem{Code: "UNAUTHENTICATED", Title: "invalid token"})
		return
	}
	switch r.URL.Path {
	case "/v1/auth/me":
		reply(w, 200, map[string]any{"user": map[string]any{"email": "admin@example.com"}})
		return
	case "/v1/settings":
		f.settings(w, r, body)
		return
	case "/v1/iam/test-permissions":
		res, _ := body["resource"].(map[string]any)
		id, _ := res["id"].(string)
		got := []any{}
		for _, p := range asList(body["permissions"]) {
			if s, _ := p.(string); f.Permissions == nil || slices.Contains(f.Permissions[id], s) {
				got = append(got, p)
			}
		}
		reply(w, 200, map[string]any{"permissions": got})
		return
	}
	for _, k := range kinds {
		if m := k.item.FindStringSubmatch(r.URL.Path); m != nil {
			id := m[1]
			if k.name == "role" {
				id = "roles/" + id
			}
			f.item(w, r, k, id, body)
			return
		}
		if m := k.coll.FindStringSubmatch(r.URL.Path); m != nil {
			parent := ""
			if len(m) > 1 {
				parent = m[1]
			}
			switch r.Method {
			case http.MethodGet:
				f.list(w, r, k, parent)
			case http.MethodPost:
				f.create(w, k, parent, body)
			default:
				reply(w, 405, problem{Title: "method not allowed"})
			}
			return
		}
	}
	reply(w, 404, problem{Code: "NOT_FOUND", Title: "no route " + r.URL.Path})
}

func (f *Server) list(w http.ResponseWriter, r *http.Request, k kind, parent string) {
	if k.parent != "" {
		pk := map[string]string{"org_id": "org", "block_id": "block", "stage_id": "stage", "subnetwork_id": "subnetwork",
			"service_account_id": "service_account"}[k.parent]
		if f.Objects[pk][parent] == nil {
			reply(w, 404, problem{Code: "NOT_FOUND", Title: "parent not found"})
			return
		}
	}
	q := r.URL.Query().Get("q")
	ids := slices.Sorted(maps.Keys(f.Objects[k.name]))
	var items []any
	for _, id := range ids {
		o := f.Objects[k.name][id]
		if k.parent != "" && o[k.parent] != parent {
			continue
		}
		if name, _ := o[map[bool]string{true: "email", false: "name"}[k.name == "user"]].(string); q != "" && !strings.Contains(name, q) {
			continue
		}
		c := maps.Clone(o)
		delete(c, "token") // the secret is only returned on create
		items = append(items, c)
	}
	start, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
	var next any
	if f.PageSize > 0 && len(items) > start+f.PageSize {
		next = strconv.Itoa(start + f.PageSize)
		items = items[start : start+f.PageSize]
	} else if start <= len(items) {
		items = items[start:]
	}
	if items == nil {
		items = []any{}
	}
	reply(w, 200, map[string]any{"items": items, "next_cursor": next})
}

func (f *Server) create(w http.ResponseWriter, k kind, parent string, body map[string]any) {
	o := maps.Clone(body)
	if o == nil {
		o = map[string]any{}
	}
	if k.parent != "" {
		o[k.parent] = parent
	}
	switch k.name {
	case "role":
		o["id"] = "roles/custom." + fmt.Sprint(o["name"])
		delete(o, "name")
	case "group":
		o["members"] = members(nil, o["members"])
	case "stage":
		if o["name"] == nil {
			o["name"] = o["stage_type"]
		}
	case "service_account":
		o["disabled"], o["managed"] = false, false
	case "hyperscaler":
		setDefault(o, "enabled", true)
		setDefault(o, "reserved_ips_per_subnet", 0.0)
	case "stage_type", "subnet_type":
		setDefault(o, "sort_order", 100.0)
		setDefault(o, "is_default", false)
	case "identity_provider":
		setDefault(o, "enabled", true)
		setDefault(o, "auto_provision", true)
		setDefault(o, "groups_claim", "groups")
		setDefault(o, "allowed_domains", []any{})
		o["redirect_uri"] = "https://ipam.example.com/v1/auth/oidc/" + fmt.Sprint(o["id"]) + "/callback"
	case "token":
		f.next++
		o["expires_at"] = "2027-01-01T00:00:00Z"
		o["token"] = fmt.Sprintf("ipam_t_secret%04d", f.next)
	}
	if pl, ok := o["prefix_length"].(float64); ok {
		f.next++
		o["cidr"] = fmt.Sprintf("10.%d.0.0/%d", f.next%256, int(pl))
		delete(o, "prefix_length")
	}
	for _, d := range []string{"description", "display_name"} {
		if _, ok := o[d]; !ok && k.name != "role" && k.name != "token" {
			o[d] = ""
		}
	}
	if _, ok := o["labels"]; !ok && k.revision && k.key == "id" && k.name != "service_account" && k.name != "identity_provider" {
		o["labels"] = map[string]any{}
	}
	if k.unique != "" {
		for _, s := range f.Objects[k.name] {
			if s[k.unique] == o[k.unique] && (k.parent == "" || s[k.parent] == parent) {
				reply(w, 409, problem{Code: "ALREADY_EXISTS", Title: fmt.Sprintf("%s %v exists", k.name, o[k.unique])})
				return
			}
		}
	}
	id, _ := o[k.key].(string)
	if id == "" {
		f.next++
		id = fmt.Sprintf("%s-%04d", k.name, f.next)
		o[k.key] = id
	}
	if k.revision {
		o["revision"] = 1.0
	}
	o["created_at"], o["updated_at"] = "2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z"
	f.Objects[k.name][id] = o
	reply(w, 201, o)
	if k.name == "token" {
		o = maps.Clone(o)
		delete(o, "token")
		f.Objects[k.name][id] = o
	}
}

// members turns user ids into manual members and keeps the synced ones of old.
func members(old any, ids any) []any {
	var out []any
	for _, m := range asList(old) {
		if mm, _ := m.(map[string]any); mm["source"] != "manual" {
			out = append(out, mm)
		}
	}
	for _, id := range asList(ids) {
		out = append(out, map[string]any{"user_id": id, "source": "manual"})
	}
	return out
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func (f *Server) checkRevision(w http.ResponseWriter, r *http.Request, k kind, o map[string]any) bool {
	im := r.Header.Get("If-Match")
	if !k.revision || im == "" {
		return true
	}
	if im != strconv.Quote(strconv.Itoa(int(o["revision"].(float64)))) {
		reply(w, 412, problem{Code: "REVISION_MISMATCH", Title: "revision mismatch"})
		return false
	}
	return true
}

func (f *Server) item(w http.ResponseWriter, r *http.Request, k kind, id string, body map[string]any) {
	o := f.Objects[k.name][id]
	if o == nil && f.Permissions != nil {
		reply(w, 403, problem{Code: "PERMISSION_DENIED", Title: "Permission denied"})
		return
	}
	if o == nil {
		reply(w, 404, problem{Code: "NOT_FOUND", Title: k.name + " not found"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		c := maps.Clone(o)
		delete(c, "token")
		reply(w, 200, c)
	case http.MethodPatch:
		if !f.checkRevision(w, r, k, o) {
			return
		}
		for key, v := range body {
			switch {
			case key == "members":
				o[key] = members(o[key], v)
			case v == nil:
				o[key] = nil
			default:
				o[key] = v
			}
		}
		if k.revision {
			o["revision"] = o["revision"].(float64) + 1
		}
		reply(w, 200, o)
	case http.MethodDelete:
		if !f.checkRevision(w, r, k, o) {
			return
		}
		if o["deletion_protection"] == true {
			reply(w, 409, problem{Code: "IN_USE", Title: "deletion protection is on"})
			return
		}
		recursive := r.URL.Query().Get("recursive") == "true"
		if k.children != "" && !recursive && f.hasChildren(k, id) {
			reply(w, 409, problem{Code: "IN_USE", Title: k.name + " has children"})
			return
		}
		f.deleteTree(k, id)
		reply(w, 204, nil)
	default:
		reply(w, 405, problem{Title: "method not allowed"})
	}
}

func (f *Server) hasChildren(k kind, id string) bool {
	ck := kindByName(k.children)
	for _, c := range f.Objects[ck.name] {
		if c[ck.parent] == id {
			return true
		}
	}
	return false
}

func (f *Server) deleteTree(k kind, id string) {
	if k.children != "" {
		ck := kindByName(k.children)
		for cid, c := range f.Objects[ck.name] {
			if c[ck.parent] == id {
				f.deleteTree(ck, cid)
			}
		}
	}
	delete(f.Objects[k.name], id)
}

func (f *Server) settings(w http.ResponseWriter, r *http.Request, body map[string]any) {
	switch r.Method {
	case http.MethodGet:
		reply(w, 200, f.Settings)
	case http.MethodPatch:
		if im := r.Header.Get("If-Match"); im != "" && im != strconv.Quote(strconv.Itoa(int(f.Settings["revision"].(float64)))) {
			reply(w, 412, problem{Code: "REVISION_MISMATCH", Title: "revision mismatch"})
			return
		}
		keys := slices.Collect(maps.Keys(body))
		sort.Strings(keys)
		for _, key := range keys {
			f.Settings[key] = body[key]
		}
		f.Settings["revision"] = f.Settings["revision"].(float64) + 1
		reply(w, 200, f.Settings)
	default:
		reply(w, 405, problem{Title: "method not allowed"})
	}
}

// setDefault sets what the server sets when a create request leaves a field out.
func setDefault(o map[string]any, k string, v any) {
	if _, ok := o[k]; !ok {
		o[k] = v
	}
}
