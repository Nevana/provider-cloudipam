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
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBigBodiesShareSlots(t *testing.T) {
	var now, most atomic.Int32
	use := func([]byte) error {
		n := now.Add(1)
		defer now.Add(-1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		time.Sleep(10 * time.Millisecond)
		return nil
	}
	var wg sync.WaitGroup
	for range 4 * bigBodies {
		wg.Go(func() {
			if answer, err := readBody(context.Background(), bytes.NewReader(make([]byte, smallBody+1)), use); answer != nil || err != nil {
				t.Error(answer, err)
			}
		})
	}
	wg.Wait()
	if n := most.Load(); n < 2 || n > bigBodies {
		t.Errorf("%d large answers at the same time, want at most %d", n, bigBodies)
	}

	for range bigBodies { // all slots taken: small answers still pass, large ones wait for ctx
		bigBodySlots <- struct{}{}
	}
	defer func() {
		for range bigBodies {
			<-bigBodySlots
		}
	}()
	nop := func([]byte) error { return nil }
	if _, err := readBody(context.Background(), bytes.NewReader(make([]byte, smallBody)), nop); err != nil {
		t.Error(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := readBody(ctx, bytes.NewReader(make([]byte, smallBody+1)), nop); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want the deadline", err)
	}
}
