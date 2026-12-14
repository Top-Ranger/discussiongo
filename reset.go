// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Marcus Soll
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
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strings"

	"github.com/Top-Ranger/discussiongo/authtoken"
	"github.com/Top-Ranger/discussiongo/database"
)

type templateResetData struct {
	ServerPath   string
	ForumName    string
	Token        string // CSRF token (login principal, anonymous)
	ResetToken   string // password reset token (only in reset mode)
	IsReset      bool
	TokenInvalid bool
	Message      string
	Translation  Translation
}

var (
	resetTemplate *template.Template

	// Rate limits against unbounded reset mail sending (email bombing):
	// per IP one request per minute with a burst of 5, per requested name
	// one request per 10 minutes with a burst of 2.
	passwordResetPerIP   = newKeyRateLimiter(1.0/60.0, 5)
	passwordResetPerName = newKeyRateLimiter(1.0/600.0, 2)
)

func init() {
	var err error

	resetTemplate, err = template.ParseFS(templateFiles, "template/passwordreset.html")
	if err != nil {
		panic(err)
	}

	router.HandleFunc("/passwordResetRequest.html", passwordResetRequestPageHandleFunc)
	router.HandleFunc("/requestPasswordReset.html", requestPasswordResetHandleFunc)
	router.HandleFunc("/resetPassword.html", resetPasswordHandleFunc)
}

func passwordResetRequestPageHandleFunc(rw http.ResponseWriter, r *http.Request) {
	if !emailConfigured() {
		http.Redirect(rw, r, fmt.Sprintf("%s/login.html", config.ServerPath), http.StatusFound)
		return
	}

	token, err := newCSRFToken(csrfLoginPrincipal)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	td := templateResetData{
		ServerPath:  config.ServerPath,
		ForumName:   config.ForumName,
		Token:       token,
		Translation: GetDefaultTranslation(),
	}
	err = resetTemplate.ExecuteTemplate(rw, "passwordreset.html", td)
	if err != nil {
		log.Println("Error executing reset template:", err)
	}
}

func requestPasswordResetHandleFunc(rw http.ResponseWriter, r *http.Request) {
	t := GetDefaultTranslation()
	returnPage := func(msg string) {
		token, err := newCSRFToken(csrfLoginPrincipal)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		td := templateResetData{
			ServerPath:  config.ServerPath,
			ForumName:   config.ForumName,
			Token:       token,
			Message:     msg,
			Translation: t,
		}
		rw.WriteHeader(http.StatusOK)
		err = resetTemplate.ExecuteTemplate(rw, "passwordreset.html", td)
		if err != nil {
			log.Println("Error executing reset template:", err)
		}
	}

	if r.Method != http.MethodPost {
		rw.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	err := r.ParseForm()
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	q := r.PostForm
	if !verifyCSRFToken(csrfLoginPrincipal, q.Get("token")) {
		rw.WriteHeader(http.StatusForbidden)
		rw.Write([]byte(t.TokenInvalid))
		return
	}

	name := q.Get("name")
	// Do not reveal whether the user exists or has an email address.
	if name == "" || !emailConfigured() {
		returnPage(t.ResetPasswordRequestSent)
		return
	}

	// Rate limit per requesting IP and per requested name (counted for any
	// name, existing or not, so limiting does not reveal anything either).
	// Over the limit the request is silently treated as sent without
	// creating a token or sending a mail.
	if !passwordResetPerIP.allow(GetRealIP(r)) || !passwordResetPerName.allow(strings.ToLower(name)) {
		returnPage(t.ResetPasswordRequestSent)
		return
	}

	u, err := database.GetUser(name)
	if err != nil || u.Email == "" {
		returnPage(t.ResetPasswordRequestSent)
		return
	}

	token, err := database.CreatePasswordResetToken(name)
	if err != nil {
		log.Println("can not create reset token:", err)
		returnPage(t.ResetPasswordRequestSent)
		return
	}

	err = sendPasswordResetMail(u.Email, name, token)
	if err != nil {
		log.Println("can not send reset mail:", err)
	}

	returnPage(t.ResetPasswordRequestSent)
}

func resetPasswordHandleFunc(rw http.ResponseWriter, r *http.Request) {
	t := GetDefaultTranslation()

	if r.Method == http.MethodGet {
		token := r.URL.Query().Get("token")
		csrfToken, err := newCSRFToken(csrfLoginPrincipal)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		valid := false
		if token != "" {
			_, err = database.GetPasswordResetUser(token)
			valid = err == nil
		}
		td := templateResetData{
			ServerPath:   config.ServerPath,
			ForumName:    config.ForumName,
			Token:        csrfToken,
			ResetToken:   token,
			IsReset:      true,
			TokenInvalid: !valid,
			Translation:  t,
		}
		rw.WriteHeader(http.StatusOK)
		err = resetTemplate.ExecuteTemplate(rw, "passwordreset.html", td)
		if err != nil {
			log.Println("Error executing reset template:", err)
		}
		return
	}

	// POST: set new password
	err := r.ParseForm()
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	q := r.PostForm
	if !verifyCSRFToken(csrfLoginPrincipal, q.Get("token")) {
		rw.WriteHeader(http.StatusForbidden)
		rw.Write([]byte(t.TokenInvalid))
		return
	}

	token := q.Get("resettoken")
	newPw := q.Get("new")

	user, err := database.GetPasswordResetUser(token)
	if err != nil {
		rw.WriteHeader(http.StatusForbidden)
		rw.Write([]byte(t.ResetTokenInvalid))
		return
	}

	if len(newPw) < config.LengthPassword {
		rw.WriteHeader(http.StatusUnauthorized)
		rw.Write([]byte(fmt.Sprintf(t.PasswortTooShort, config.LengthPassword)))
		return
	}

	err = database.EditPassword(user, newPw)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	// single use + invalidate all sessions
	database.DeletePasswordResetToken(token)
	_, err = authtoken.DeleteUserToken(user)
	if err != nil {
		log.Printf("Can not delete auth tokens for '%s' after password reset: %s", user, err.Error())
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/login.html", config.ServerPath), http.StatusFound)
}
