// SPDX-License-Identifier: Apache-2.0
// Copyright 2024 Marcus Soll
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Top-Ranger/discussiongo/database"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
	})
}

func TestChainOrder(t *testing.T) {
	var order []string
	mw := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(rw, r)
			})
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	chain(okHandler(), mw("first"), mw("second")).ServeHTTP(rec, req)

	if len(order) != 2 || order[0] != "first" || order[1] != "second" {
		t.Errorf("expected [first second], got %v", order)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
}

func TestAuthFromContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	loggedIn, user := authFromContext(req.Context())
	if loggedIn || user != "" {
		t.Errorf("expected anonymous context, got loggedIn=%v user=%q", loggedIn, user)
	}

	ctx := contextWithAuth(req.Context(), true, "alice")
	loggedIn, user = authFromContext(ctx)
	if !loggedIn || user != "alice" {
		t.Errorf("expected loggedIn=true user=alice, got loggedIn=%v user=%q", loggedIn, user)
	}
}

func TestAuthMiddlewareAnonymous(t *testing.T) {
	var gotLoggedIn bool
	var gotUser string
	h := authMiddleware(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		gotLoggedIn, gotUser = authFromContext(r.Context())
		rw.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if gotLoggedIn || gotUser != "" {
		t.Errorf("expected anonymous, got loggedIn=%v user=%q", gotLoggedIn, gotUser)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
}

func TestRequireLogin(t *testing.T) {
	h := requireLogin(okHandler())

	// Anonymous: redirect to login page
	req := httptest.NewRequest(http.MethodGet, "/user.html", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Errorf("expected redirect for anonymous, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/login.html" {
		t.Errorf("expected redirect to /login.html, got %q", loc)
	}

	// Logged in via context: passes through
	req = httptest.NewRequest(http.MethodGet, "/user.html", nil)
	req = req.WithContext(contextWithAuth(req.Context(), true, "alice"))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for logged in user, got %d", rec.Code)
	}
}

func TestRequireAdmin(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := database.InitDB(""); err != nil {
		t.Skipf("no database backend available: %s", err)
	}

	if err := database.AddUser("adminuser", "passwordpassword", true); err != nil {
		t.Fatalf("can not create admin user: %s", err)
	}
	if err := database.AddUser("normaluser", "passwordpassword", false); err != nil {
		t.Fatalf("can not create normal user: %s", err)
	}

	h := requireAdmin(okHandler())

	// Anonymous: redirect to login page
	req := httptest.NewRequest(http.MethodGet, "/usermanagement.html", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login.html" {
		t.Errorf("expected redirect to /login.html for anonymous, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	// Logged in but not admin: redirect to front page
	req = httptest.NewRequest(http.MethodGet, "/usermanagement.html", nil)
	req = req.WithContext(contextWithAuth(req.Context(), true, "normaluser"))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/" {
		t.Errorf("expected redirect to / for non-admin, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	// Admin: passes through
	req = httptest.NewRequest(http.MethodGet, "/usermanagement.html", nil)
	req = req.WithContext(contextWithAuth(req.Context(), true, "adminuser"))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for admin, got %d", rec.Code)
	}
}

func TestRequireReadAccess(t *testing.T) {
	oldCanReadWithoutRegister := config.CanReadWithoutRegister
	defer func() { config.CanReadWithoutRegister = oldCanReadWithoutRegister }()

	h := requireReadAccess(okHandler())

	// Private forum (CanReadWithoutRegister=false): anonymous is redirected
	config.CanReadWithoutRegister = false
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login.html" {
		t.Errorf("private forum, anonymous: expected redirect to /login.html, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	// Private forum, logged in: passes through
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(contextWithAuth(req.Context(), true, "alice"))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("private forum, logged in: expected 200, got %d", rec.Code)
	}

	// Public forum (CanReadWithoutRegister=true): anonymous passes through
	config.CanReadWithoutRegister = true
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("public forum, anonymous: expected 200, got %d", rec.Code)
	}
}

func TestNoCacheMiddleware(t *testing.T) {
	h := noCacheMiddleware(okHandler())

	// Dynamic path: no-cache header is set
	req := httptest.NewRequest(http.MethodGet, "/topic.html", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache, no-store, must-revalidate" {
		t.Errorf("dynamic path: expected no-cache header, got %q", cc)
	}

	// Static paths: header is left to the static handler
	for _, p := range []string{"/static/x.css", "/font/x.ttf", "/js/x.js", "/css/x.css"} {
		req = httptest.NewRequest(http.MethodGet, p, nil)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if cc := rec.Header().Get("Cache-Control"); cc != "" {
			t.Errorf("static path %s: expected no Cache-Control from middleware, got %q", p, cc)
		}
	}
}

func TestBodyLimitMiddleware(t *testing.T) {
	oldFileMaxMB := config.FileMaxMB
	defer func() { config.FileMaxMB = oldFileMaxMB }()
	config.FileMaxMB = 1 // limit: 1_000_000 bytes

	readBody := func(rw http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		if err != nil {
			rw.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		rw.WriteHeader(http.StatusOK)
	}
	h := bodyLimitMiddleware(http.HandlerFunc(readBody))

	// Small body: passes through
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("hello"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("small body: expected 200, got %d", rec.Code)
	}

	// Oversized body: read fails
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("a", 1000001)))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body: expected 413, got %d", rec.Code)
	}
}

func TestRecoveryMiddleware(t *testing.T) {
	h := recoveryMiddleware(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 after panic, got %d", rec.Code)
	}
}
