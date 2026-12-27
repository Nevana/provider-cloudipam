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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// One provider serves many ProviderConfigs, and each may name another server.
// These limits keep the answers of one server from using up the memory that
// all of them share.
const (
	maxBody     = 8 << 20   // of one answer
	smallBody   = 128 << 10 // answers up to this size need no slot
	bigBodies   = 8         // answers above smallBody held at the same time, over all servers
	maxHeader   = 128 << 10 // of the headers of one answer
	pageSize    = 100       // objects asked for per page
	maxPageSize = 1000      // objects accepted per page; some collections have only one page
	maxPages    = 1000      // of one collection
	maxMessage  = 1024      // characters of a server message in an error, which ends up in a condition
)

var bigBodySlots = make(chan struct{}, bigBodies)

var errBodyTooLarge = fmt.Errorf("cloudipam: the answer is larger than %d MiB", maxBody>>20)

// readBody reads an answer and passes it to use. use returns before another
// large answer takes the memory. answer is the error of use or a body that is
// too large, err a failed read.
func readBody(ctx context.Context, body io.Reader, use func([]byte) error) (answer, err error) {
	data, err := io.ReadAll(io.LimitReader(body, smallBody+1))
	if err != nil {
		return nil, err
	}
	if len(data) <= smallBody {
		return use(data), nil
	}
	select {
	case bigBodySlots <- struct{}{}:
		defer func() { <-bigBodySlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	buf := bytes.NewBuffer(data)
	if _, err := buf.ReadFrom(io.LimitReader(body, int64(maxBody+1-len(data)))); err != nil {
		return nil, err
	}
	if buf.Len() > maxBody {
		return errBodyTooLarge, nil
	}
	return use(buf.Bytes()), nil
}

// pageItems decodes the objects of a page and stops at maxPageSize: a short
// text such as [{},{},...] would otherwise grow to many times its size.
type pageItems[T any] []T

// UnmarshalJSON implements json.Unmarshaler.
func (p *pageItems[T]) UnmarshalJSON(data []byte) error {
	*p = nil
	if bytes.Equal(data, []byte("null")) {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if t, err := d.Token(); err != nil || t != json.Delim('[') {
		return errors.New("items is not a list")
	}
	for d.More() {
		if len(*p) == maxPageSize {
			return fmt.Errorf("more than %d objects on one page", maxPageSize)
		}
		var v T
		if err := d.Decode(&v); err != nil {
			return err
		}
		*p = append(*p, v)
	}
	return nil
}

// shorten cuts a message of the server to maxMessage characters.
func shorten(s string) string {
	if r := []rune(s); len(r) > maxMessage {
		return string(r[:maxMessage]) + "…"
	}
	return s
}
