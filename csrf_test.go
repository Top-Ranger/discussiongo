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
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCSRFTokenRoundtrip(t *testing.T) {
	token, err := newCSRFToken("alice")
	if err != nil {
		t.Fatalf("can not create token: %s", err)
	}
	if !verifyCSRFToken("alice", token) {
		t.Error("fresh token should verify for its principal")
	}
}

func TestCSRFTokenUniquePerIssue(t *testing.T) {
	t1, err := newCSRFToken("alice")
	if err != nil {
		t.Fatalf("can not create token: %s", err)
	}
	t2, err := newCSRFToken("alice")
	if err != nil {
		t.Fatalf("can not create token: %s", err)
	}
	if t1 == t2 {
		t.Error("two tokens for the same principal should differ (one per page)")
	}
}

func TestCSRFTokenBoundToPrincipal(t *testing.T) {
	token, err := newCSRFToken("alice")
	if err != nil {
		t.Fatalf("can not create token: %s", err)
	}
	if verifyCSRFToken("bob", token) {
		t.Error("token of alice must not verify for bob")
	}
}

func TestCSRFTokenExpired(t *testing.T) {
	token, err := newCSRFTokenWithTTL("alice", -1*time.Minute)
	if err != nil {
		t.Fatalf("can not create token: %s", err)
	}
	if verifyCSRFToken("alice", token) {
		t.Error("expired token must not verify")
	}
}

func TestCSRFTokenInvalid(t *testing.T) {
	for _, token := range []string{"", "garbage", "AAAA", strings.Repeat("A", 100)} {
		if verifyCSRFToken("alice", token) {
			t.Errorf("invalid token %q must not verify", token)
		}
	}

	token, err := newCSRFToken("alice")
	if err != nil {
		t.Fatalf("can not create token: %s", err)
	}
	tampered := "X" + token[1:]
	if verifyCSRFToken("alice", tampered) {
		t.Error("tampered token must not verify")
	}
}

func csrfAuthedRequest(method, target, body, contentType string, principal string) (*http.Request, *httptest.ResponseRecorder, http.Handler) {
	h := requireCSRFToken(okHandler())
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", contentType)
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	req = req.WithContext(contextWithAuth(req.Context(), true, principal))
	return req, httptest.NewRecorder(), h
}

func TestRequireCSRFToken(t *testing.T) {
	token, err := newCSRFToken("alice")
	if err != nil {
		t.Fatalf("can not create token: %s", err)
	}

	// State changing requests must use POST: GET is rejected even with a valid token in the URL query
	req, rec, h := csrfAuthedRequest(http.MethodGet, "/deleteTopic.html?id=1&token="+url.QueryEscape(token), "", "", "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET with token in URL query: expected 405, got %d", rec.Code)
	}

	// Token in the URL query of a POST request is not accepted either
	req, rec, h = csrfAuthedRequest(http.MethodPost, "/deleteTopic.html?id=1&token="+url.QueryEscape(token), "", "", "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("POST with token only in URL query: expected 403, got %d", rec.Code)
	}

	// Missing token
	form0 := url.Values{"post": {"hello"}}
	req, rec, h = csrfAuthedRequest(http.MethodPost, "/newPost.html", form0.Encode(), "application/x-www-form-urlencoded", "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("missing token: expected 403, got %d", rec.Code)
	}

	// Token of another user
	formOther := url.Values{"token": {token}, "post": {"hello"}}
	req, rec, h = csrfAuthedRequest(http.MethodPost, "/newPost.html", formOther.Encode(), "application/x-www-form-urlencoded", "bob")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("token of other user: expected 403, got %d", rec.Code)
	}

	// Valid token in POST form
	form := url.Values{"token": {token}, "post": {"hello"}}
	req, rec, h = csrfAuthedRequest(http.MethodPost, "/newPost.html", form.Encode(), "application/x-www-form-urlencoded", "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("valid token in POST form: expected 200, got %d", rec.Code)
	}

	// Valid token in multipart form
	var buf strings.Builder
	w := multipart.NewWriter(&buf)
	if err := w.WriteField("token", token); err != nil {
		t.Fatalf("can not write field: %s", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("can not close writer: %s", err)
	}
	req, rec, h = csrfAuthedRequest(http.MethodPost, "/getFormattedPost/", buf.String(), w.FormDataContentType(), "alice")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("valid token in multipart form: expected 200, got %d", rec.Code)
	}

	// Anonymous user is redirected to login
	h = requireCSRFToken(okHandler())
	req = httptest.NewRequest(http.MethodGet, "/deleteTopic.html?id=1&token="+url.QueryEscape(token), nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login.html" {
		t.Errorf("anonymous: expected redirect to /login.html, got %d %q", rec.Code, rec.Header().Get("Location"))
	}
}
