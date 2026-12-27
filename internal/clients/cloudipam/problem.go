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

package cloudipam

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// maxListed is the most fields or conflicts that a message names.
const maxListed = 10

// APIError is a problem response of the server.
type APIError struct {
	Status        int
	Code          string
	Title, Detail string
	Errors        pageItems[FieldError]
	Conflicts     pageItems[Conflict]
}

// FieldError says why the server refused a field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (f FieldError) String() string {
	if f.Field == "" {
		return f.Message
	}
	return f.Field + " " + f.Message
}

// Conflict is an object whose range is in the way.
type Conflict struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
	CIDR string `json:"cidr"`
}

func (c Conflict) String() string {
	return fmt.Sprintf("%s %s %s (%s)", strings.ReplaceAll(c.Kind, "_", " "), c.Name, c.CIDR, c.ID)
}

// Error is the same for the same problem, so that events do not repeat: no
// request id, and the lists in a fixed order.
func (e *APIError) Error() string {
	msg := strings.TrimSpace(e.Title)
	switch d := strings.TrimSpace(e.Detail); {
	case msg == "":
		msg = d
	case d != "" && !strings.EqualFold(msg, d):
		msg += ": " + d
	}
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	status := strings.TrimSpace(fmt.Sprintf("%d %s", e.Status, e.Code))
	return shorten("cloudipam: "+status+": "+msg) + list("; refused: ", e.Errors) + list("; in conflict with: ", e.Conflicts)
}

// Is makes a 404 match ErrNotFound.
func (e *APIError) Is(target error) bool {
	return target == ErrNotFound && e.Status == http.StatusNotFound
}

func list[T fmt.Stringer](intro string, items []T) string {
	if len(items) == 0 {
		return ""
	}
	var texts []string
	for _, i := range items {
		texts = append(texts, i.String())
	}
	slices.SortFunc(texts, cmp.Compare)
	more := ""
	if n := len(texts) - maxListed; n > 0 {
		texts, more = texts[:maxListed], fmt.Sprintf(" and %d more", n)
	}
	return intro + shorten(strings.Join(texts, "; ")) + more
}

func apiError(status int, data []byte) error {
	if status == http.StatusPreconditionFailed {
		return ErrStale
	}
	e := &APIError{}
	_ = json.Unmarshal(data, e) // problem+json, or the page of a proxy
	e.Status = status
	return e
}

// redirectError names the address of a redirect without its query, which may
// hold secrets.
func redirectError(resp *http.Response, path string) error {
	e := &APIError{Status: resp.StatusCode, Title: "the server answers with a redirect"}
	if to, err := resp.Location(); err == nil {
		path, _, _ = strings.Cut(path, "?")
		e.Title = fmt.Sprintf("the server redirects to %s://%s%s", to.Scheme, to.Host, strings.TrimSuffix(to.EscapedPath(), path))
	}
	e.Detail = "redirects are not followed; set url to the address of cloudipam itself"
	return e
}
