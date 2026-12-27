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

// Package cloudipam is a small client for the cloudipam REST API.
package cloudipam

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
)

// Client talks to one cloudipam server with one token. It is safe for
// concurrent use.
type Client struct {
	url, token, userAgent string
	http                  *http.Client
	log                   logging.Logger
	backoff               time.Duration // first retry delay, doubled per attempt
	maxWait               time.Duration // upper bound of one wait, also for Retry-After
	maxAttempts           int           // 1 + the number of retries
}

// ErrNotFound marks a 404.
var ErrNotFound = errors.New("not found")

// ErrStale marks a 412: the object changed since it was observed. The next
// reconcile observes it again.
var ErrStale = errors.New("the object changed on the server since it was observed; it is observed again")

// APIError is a problem response of the server.
type APIError struct {
	Status        int
	Code          string
	Title, Detail string
}

func (e *APIError) Error() string {
	msg := strings.TrimSpace(e.Title + " " + e.Detail)
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	if e.Code != "" {
		return fmt.Sprintf("cloudipam: %d %s: %s", e.Status, e.Code, msg)
	}
	return fmt.Sprintf("cloudipam: %d: %s", e.Status, msg)
}

// IsNotFound reports whether err is a 404.
func IsNotFound(err error) bool { return errors.Is(err, ErrNotFound) }

// IsConflict reports whether err is a 409 (in use, deletion protection, name taken).
func IsConflict(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusConflict
}

// Do sends a JSON request and retries transient failures. ifMatch > 0 adds
// If-Match: "<revision>". The response is decoded into out unless out is nil
// or the response is empty.
func (c *Client) Do(ctx context.Context, method, path string, body any, ifMatch int64, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	for attempt := 1; ; attempt++ {
		r := c.send(ctx, method, path, payload, ifMatch, out)
		c.log.Debug("cloudipam request", "method", method, "path", path, "status", r.status, // never the token
			"durationMs", r.duration.Milliseconds(), "attempt", attempt, "failed", r.err != nil)
		if attempt >= c.maxAttempts || ctx.Err() != nil || !retryable(method, r) {
			return r.error()
		}
		if err := c.wait(ctx, attempt, r.retryAfter); err != nil {
			return err
		}
	}
}

type result struct {
	status     int
	retryAfter string
	err        error // no complete answer: the network failed
	answer     error // what the answer means: a problem of the server, or not usable
	duration   time.Duration
}

func (r result) error() error {
	if r.err != nil {
		return &unconfirmedError{r.err}
	}
	if r.answer != nil && r.status < 300 {
		return &unconfirmedError{r.answer}
	}
	return r.answer
}

func (c *Client) send(ctx context.Context, method, path string, payload []byte, ifMatch int64, out any) result {
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, bytes.NewReader(payload))
	if err != nil {
		return result{err: err}
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if ifMatch > 0 {
		req.Header.Set("If-Match", strconv.Quote(strconv.FormatInt(ifMatch, 10)))
	}
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		return result{err: err, duration: time.Since(start)}
	}
	defer func() { _ = resp.Body.Close() }()
	r := result{status: resp.StatusCode, retryAfter: resp.Header.Get("Retry-After")}
	r.answer, r.err = readBody(ctx, resp.Body, func(data []byte) error { return decode(resp.StatusCode, data, out) })
	r.duration = time.Since(start)
	return r
}

// retryable: a POST may have been processed when the connection drops or a
// gateway fails, so only GET, PATCH, PUT and DELETE are repeated then (the
// writes carry If-Match). 429 and 503 mean "not processed" and are retried
// for every method.
func retryable(method string, r result) bool {
	idempotent := method != http.MethodPost
	switch {
	case r.err != nil:
		return idempotent
	case r.status == http.StatusTooManyRequests, r.status == http.StatusServiceUnavailable:
		return true
	case r.status == http.StatusBadGateway, r.status == http.StatusGatewayTimeout:
		return idempotent
	}
	return false
}

// wait sleeps before the next attempt: exponential backoff with jitter, or
// Retry-After, at most maxWait.
func (c *Client) wait(ctx context.Context, attempt int, retryAfter string) error {
	d := c.backoff<<(attempt-1) + rand.N(c.backoff) //nolint:gosec // jitter, not security
	if secs, err := strconv.Atoi(retryAfter); err == nil && secs >= 0 {
		d = time.Duration(secs) * time.Second
	}
	t := time.NewTimer(min(d, c.maxWait))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func decode(status int, data []byte, out any) error {
	switch {
	case status >= 300:
		return apiError(status, data)
	case out == nil || len(bytes.TrimSpace(data)) == 0:
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode cloudipam response: %w", err)
	}
	return nil
}

func apiError(status int, data []byte) error {
	switch status {
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusPreconditionFailed:
		return ErrStale
	}
	e := &APIError{Status: status}
	_ = json.Unmarshal(data, e) // problem+json: title, detail, code
	e.Code, e.Title, e.Detail = shorten(e.Code), shorten(e.Title), shorten(e.Detail)
	return e
}

// Get reads one object.
func Get[T any](ctx context.Context, c *Client, path string) (*T, error) {
	var out T
	if err := c.Do(ctx, http.MethodGet, path, nil, 0, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Send writes body and decodes the answer.
func Send[T any](ctx context.Context, c *Client, method, path string, body any, ifMatch int64) (*T, error) {
	var out T
	if err := c.Do(ctx, method, path, body, ifMatch, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Each calls fn with every object of a collection, page by page, without
// keeping them. query is added to the URL. fn stops the iteration by returning
// an error.
func Each[T any](ctx context.Context, c *Client, path string, query url.Values, fn func(*T) error) error {
	q := url.Values{}
	for k, v := range query {
		q[k] = v
	}
	q.Set("limit", strconv.Itoa(pageSize))
	for page := 0; page < maxPages; page++ {
		var p struct {
			Items      pageItems[T] `json:"items"`
			NextCursor *string      `json:"next_cursor"`
		}
		if err := c.Do(ctx, http.MethodGet, path+"?"+q.Encode(), nil, 0, &p); err != nil {
			return err
		}
		for i := range p.Items {
			if err := fn(&p.Items[i]); err != nil {
				return err
			}
		}
		if p.NextCursor == nil || *p.NextCursor == "" {
			return nil
		}
		q.Set("cursor", *p.NextCursor)
	}
	return errors.New("cloudipam: too many pages")
}

// Path joins escaped segments: Path("/v1/orgs/%s/blocks", id).
func Path(format string, ids ...string) string {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = url.PathEscape(id)
	}
	return fmt.Sprintf(format, args...)
}

// URL is the base URL of the server.
func (c *Client) URL() string { return c.url }
