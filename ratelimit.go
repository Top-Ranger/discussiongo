// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Marcus Soll
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// keyRateLimiter rate limits requests per key (e.g. per IP or per user) using
// one golang.org/x/time/rate token bucket per key.
type keyRateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	rate     rate.Limit
	burst    int
}

// newKeyRateLimiter creates a limiter allowing on average rate requests per
// second per key, with burst requests at once. Idle buckets are removed by a
// background goroutine so the map stays bounded.
func newKeyRateLimiter(requestsPerSecond float64, burst int) *keyRateLimiter {
	k := &keyRateLimiter{
		limiters: make(map[string]*rate.Limiter),
		rate:     rate.Limit(requestsPerSecond),
		burst:    burst,
	}
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			k.mu.Lock()
			k.limiters = make(map[string]*rate.Limiter)
			k.mu.Unlock()
		}
	}()
	return k
}

// allow records a request for key and reports whether it is within the limit.
func (k *keyRateLimiter) allow(key string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()

	l, ok := k.limiters[key]
	if !ok {
		l = rate.NewLimiter(k.rate, k.burst)
		k.limiters[key] = l
	}
	return l.Allow()
}
