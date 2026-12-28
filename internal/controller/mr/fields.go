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
	"maps"
	"net/netip"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
)

// Diff collects the fields where the desired state (spec.forProvider)
// differs from the observed state. A nil desired value is not managed and
// never differs. Body is the JSON merge patch that fixes the differences.
type Diff struct {
	Body    map[string]any
	fields  []string
	blocked string // why the differences cannot be fixed
}

// NewDiff returns an empty Diff.
func NewDiff() *Diff { return &Diff{Body: map[string]any{}} }

func (d *Diff) add(field, jsonName string, v any) {
	d.Body[jsonName] = v
	d.fields = append(d.fields, field)
}

// UpToDate is true when nothing differs.
func (d *Diff) UpToDate() bool { return len(d.fields) == 0 }

// String names the differing fields, for the reconciler's debug log.
func (d *Diff) String() string {
	if d.UpToDate() {
		return ""
	}
	return "spec.forProvider differs from the server in: " + strings.Join(d.fields, ", ")
}

// Block records a difference that no update can fix. Patch returns message.
func (d *Diff) Block(field, message string) {
	d.fields = append(d.fields, field)
	d.blocked = message
}

// Parent compares the id of the parent, which cannot change.
func (d *Diff) Parent(field string, want *string, got string) {
	if want != nil && !strings.EqualFold(*want, got) {
		d.Block(field, fmt.Sprintf("spec.forProvider.%s cannot change from %s to %s: delete the object and create it again", field, got, *want))
	}
}

// PrefixLength compares the length asked for with the allocated range, which
// keeps its length.
func (d *Diff) PrefixLength(want *int64, cidr string) {
	p, err := netip.ParsePrefix(cidr)
	if want != nil && err == nil && int64(p.Bits()) != *want {
		d.Block("prefixLength", fmt.Sprintf("spec.forProvider.prefixLength is %d but the range is %s: set cidr to change the range, "+
			"or delete the object and create it again", *want, cidr))
	}
}

// CIDR compares ranges; other spellings of the same range do not differ.
func (d *Diff) CIDR(want *string, got string) {
	if want == nil {
		return
	}
	w, errW := netip.ParsePrefix(*want)
	g, errG := netip.ParsePrefix(got)
	if errW != nil || errG != nil || w != g {
		d.Str("cidr", "cidr", want, got)
	}
}

// Str compares a string field.
func (d *Diff) Str(field, jsonName string, want *string, got string) {
	if want != nil && *want != got {
		d.add(field, jsonName, *want)
	}
}

// Bool compares a bool field.
func (d *Diff) Bool(field, jsonName string, want *bool, got bool) {
	if want != nil && *want != got {
		d.add(field, jsonName, *want)
	}
}

// Int compares an integer field.
func (d *Diff) Int(field, jsonName string, want *int64, got int64) {
	if want != nil && *want != got {
		d.add(field, jsonName, *want)
	}
}

// Float compares a number field; present is false when the server has no value.
func (d *Diff) Float(field, jsonName string, want *float64, got float64, present bool) {
	if want != nil && (!present || *want != got) {
		d.add(field, jsonName, *want)
	}
}

// Map compares a string map; a desired nil map is not managed, an empty one
// clears the server's map.
func (d *Diff) Map(field, jsonName string, want, got map[string]string) {
	if want != nil && !maps.Equal(want, got) && (len(want) != 0 || len(got) != 0) {
		d.add(field, jsonName, want)
	}
}

// JSON adds a value that the caller found to differ; clear sends null.
func (d *Diff) JSON(field, jsonName string, v any, clearIt bool) {
	if clearIt {
		v = nil
	}
	d.add(field, jsonName, v)
}

// Set compares a list without regard to order or duplicates.
func (d *Diff) Set(field, jsonName string, want, got []string) {
	if want != nil && !SameSet(want, got) {
		d.add(field, jsonName, SortedSet(want))
	}
}

// List adds a list that the caller found to differ.
func (d *Diff) List(field, jsonName string, v any) { d.add(field, jsonName, v) }

// SameSet reports whether a and b hold the same strings.
func SameSet(a, b []string) bool { return slices.Equal(SortedSet(a), SortedSet(b)) }

// SortedSet returns the distinct strings of s in order; never nil.
func SortedSet(s []string) []string {
	out := slices.Clone(s)
	sort.Strings(out)
	return append([]string{}, slices.Compact(out)...)
}

// Late initialization copies values the server chose (defaults) into fields
// the user left unset, so that later changes on the server are seen as drift.
// Zero values are not copied: they carry no information and would only add
// noise to the spec. Each function reports whether it changed the spec.

// LateInitStr sets *p to v when *p is nil and v is not empty.
func LateInitStr(p **string, v string) bool {
	if *p != nil || v == "" {
		return false
	}
	*p = &v
	return true
}

// LateInitBool sets *p to v when *p is nil and v is true.
func LateInitBool(p **bool, v bool) bool {
	if *p != nil || !v {
		return false
	}
	*p = &v
	return true
}

// LateInitInt sets *p to v when *p is nil and v is not zero.
func LateInitInt(p **int64, v int64) bool {
	if *p != nil || v == 0 {
		return false
	}
	*p = &v
	return true
}

// LateInitMap sets *p to a copy of v when *p is nil and v is not empty.
func LateInitMap(p *map[string]string, v map[string]string) bool {
	if *p != nil || len(v) == 0 {
		return false
	}
	*p = maps.Clone(v)
	return true
}

// LateInitList sets *p to a copy of v when *p is nil and v is not empty.
func LateInitList(p *[]string, v []string) bool {
	if *p != nil || len(v) == 0 {
		return false
	}
	*p = slices.Clone(v)
	return true
}

// Any reports whether any of the late-initialization results is true; all are
// evaluated.
func Any(changed ...bool) bool { return slices.Contains(changed, true) }

// Put adds a set optional value to a request body.
func Put[V any](body map[string]any, jsonName string, v *V) {
	if v != nil {
		body[jsonName] = *v
	}
}

// PutMap adds a set map to a request body.
func PutMap(body map[string]any, jsonName string, v map[string]string) {
	if v != nil {
		body[jsonName] = v
	}
}

// Deref returns *p, or the zero value.
func Deref[V any](p *V) V {
	if p == nil {
		var zero V
		return zero
	}
	return *p
}

// FindByName returns the single object of a collection whose key equals name,
// or nil when there is none. The collection is filtered with q (a substring
// match on name) to keep the list short. Several matches are an error, so an
// object is never adopted by mistake.
func FindByName[T any](ctx context.Context, c *cloudipam.Client, listPath, name string, key func(*T) string) (*T, error) {
	var found *T
	err := cloudipam.Each(ctx, c, listPath, url.Values{"q": {name}}, func(o *T) error {
		if key(o) != name {
			return nil
		}
		if found != nil {
			return fmt.Errorf("several objects at %s are named %q; set the crossplane.io/external-name annotation", listPath, name)
		}
		found = o
		return nil
	})
	if err != nil {
		return nil, err
	}
	return found, nil
}
