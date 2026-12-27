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
	"errors"
	"net"
	"net/http"
)

// unconfirmedError marks a request without a usable answer.
type unconfirmedError struct{ error }

func (e *unconfirmedError) Unwrap() error { return e.error }

// IsUnconfirmed reports whether the server may have done what a failed write
// asked for: the answer was lost or unusable, or a gateway answered instead.
func IsUnconfirmed(err error) bool {
	var a *APIError
	if errors.As(err, &a) {
		return a.Status == http.StatusBadGateway || a.Status == http.StatusGatewayTimeout
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" { // never sent
		return false
	}
	var u *unconfirmedError
	return errors.As(err, &u)
}

// IsForbidden reports whether err is a 403.
func IsForbidden(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusForbidden
}
