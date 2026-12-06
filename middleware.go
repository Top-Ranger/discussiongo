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
	"context"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/Top-Ranger/discussiongo/database"
)

// Middleware wraps an http.Handler with additional behavior.
type Middleware func(http.Handler) http.Handler

// router is the central mux all routes are registered on.
var router = http.NewServeMux()

// chain applies middlewares to a handler. The first middleware is the outermost one.
func chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

type contextKey string

const contextKeyAuth contextKey = "auth"

type authContext struct {
	loggedIn bool
	user     string
}

func contextWithAuth(ctx context.Context, loggedIn bool, user string) context.Context {
	return context.WithValue(ctx, contextKeyAuth, authContext{loggedIn: loggedIn, user: user})
}

// authFromContext returns the authentication state stored by authMiddleware.
func authFromContext(ctx context.Context) (bool, string) {
	a, ok := ctx.Value(contextKeyAuth).(authContext)
	if !ok {
		return false, ""
	}
	return a.loggedIn, a.user
}

// recoveryMiddleware catches panics in handlers and answers with a 500 instead of crashing the connection.
func recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic while handling %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
				rw.WriteHeader(http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(rw, r)
	})
}

// noCacheMiddleware marks all dynamic (non-static) responses as non-cacheable.
// Static files keep their own long-lived Cache-Control set by the static handler.
func noCacheMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !isStaticPath(r.URL.Path) {
			rw.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		}
		next.ServeHTTP(rw, r)
	})
}

func blindError(rw http.ResponseWriter, r *http.Request, err error) {
	log.Printf("error while handling %s %s: %v", r.Method, r.URL.Path, err)
	rw.Write([]byte(GetDefaultTranslation().ErrorOccured))
}

func isStaticPath(path string) bool {
	for _, prefix := range []string{"/static/", "/font/", "/js/", "/css/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// bodyLimitMiddleware caps the request body size to protect against oversized requests.
func bodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if maxBytes := int64(config.FileMaxMB) * 1000000; maxBytes > 0 {
			r.Body = http.MaxBytesReader(rw, r.Body, maxBytes)
		}
		next.ServeHTTP(rw, r)
	})
}

// authMiddleware validates the session cookie of every request (refreshing it if needed)
// and stores the result in the request context for handlers and other middlewares.
func authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		loggedIn, user := TestUser(r, rw)
		next.ServeHTTP(rw, r.WithContext(contextWithAuth(r.Context(), loggedIn, user)))
	})
}

// requireReadAccess allows anonymous access only if the forum is configured to be readable
// without registration (config.CanReadWithoutRegister). Otherwise anonymous users are
// redirected to the login page.
func requireReadAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		loggedIn, _ := authFromContext(r.Context())
		if !config.CanReadWithoutRegister && !loggedIn {
			http.Redirect(rw, r, fmt.Sprintf("%s/login.html", config.ServerPath), http.StatusFound)
			return
		}
		next.ServeHTTP(rw, r)
	})
}

// requireCSRFToken verifies the CSRF token of state changing requests against the logged in user.
// State changing requests must use POST; the token is only read from the "token" field of the
// POST body, never from the URL query. Requests with a wrong method are rejected with 405,
// requests without a valid, unexpired token for the current user with 403.
func requireCSRFToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		loggedIn, user := authFromContext(r.Context())
		if !loggedIn {
			http.Redirect(rw, r, fmt.Sprintf("%s/login.html", config.ServerPath), http.StatusFound)
			return
		}

		if r.Method != http.MethodPost {
			rw.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		var err error
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			err = r.ParseMultipartForm(int64(config.FileMaxMB) * 1000000)
		} else {
			err = r.ParseForm()
		}
		if err != nil {
			rw.WriteHeader(http.StatusBadRequest)
			blindError(rw, r, err)
			return
		}

		if !verifyCSRFToken(user, r.PostForm.Get("token")) {
			t := GetDefaultTranslation()
			rw.WriteHeader(http.StatusForbidden)
			rw.Write([]byte(t.TokenInvalid))
			return
		}
		next.ServeHTTP(rw, r)
	})
}

// requireLogin only lets authenticated users through, others are redirected to the login page.
func requireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		loggedIn, _ := authFromContext(r.Context())
		if !loggedIn {
			http.Redirect(rw, r, fmt.Sprintf("%s/login.html", config.ServerPath), http.StatusFound)
			return
		}
		next.ServeHTTP(rw, r)
	})
}

// requireAdmin only lets authenticated admins through.
// Anonymous users are redirected to the login page, non-admin users to the front page.
func requireAdmin(next http.Handler) http.Handler {
	return requireLogin(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, user := authFromContext(r.Context())
		isAdmin, err := database.IsAdmin(user)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		if !isAdmin {
			http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
			return
		}
		next.ServeHTTP(rw, r)
	}))
}
