// SPDX-License-Identifier: Apache-2.0
// Copyright 2020,2021,2022,2024,2026 Marcus Soll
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
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/Top-Ranger/discussiongo/accesstimes"
	"github.com/Top-Ranger/discussiongo/authtoken"
	"github.com/Top-Ranger/discussiongo/database"
	"github.com/Top-Ranger/discussiongo/events"
	"github.com/Top-Ranger/discussiongo/files"
)

type templateUserData struct {
	ServerPath              string
	ForumName               string
	User                    string
	Comment                 template.HTML
	CommentUnescaped        string
	HasComment              bool
	IsAdmin                 bool
	CanInvite               bool
	LastSeen                string
	Invitations             []string
	Sessions                []sessionData
	HasAvatar               bool
	Email                   string
	EmailNotifications      bool
	ServerPrefix            string
	CreateInvitationMessage string
	Token                   string
	Translation             Translation
}

type sessionData struct {
	ID         string
	ValidUntil string
	Current    bool
}

var (
	userTemplate        *template.Template
	protectedUserRegexp = regexp.MustCompile("(?i)S\\s*Y\\s*S\\s*T\\s*E\\s*M")
	whitespaceRegexp    = regexp.MustCompile(`\s`)
)

func init() {
	var err error

	userTemplate, err = template.ParseFS(templateFiles, "template/user.html")
	if err != nil {
		panic(err)
	}

	router.Handle("/user.html", requireLogin(http.HandlerFunc(userHandleFunc)))
	router.Handle("/password.html", requireLogin(requireCSRFToken(http.HandlerFunc(userChangePasswordHandleFunc))))
	router.Handle("/comment.html", requireLogin(requireCSRFToken(http.HandlerFunc(userChangeCommentHandleFunc))))
	router.Handle("/newInvitation.html", requireLogin(requireCSRFToken(http.HandlerFunc(userAddInvitationHandleFunc))))
	router.Handle("/deleteInvitation.html", requireLogin(requireCSRFToken(http.HandlerFunc(userDeleteInvitationHandleFunc))))
	router.Handle("/deleteUser.html", requireLogin(requireCSRFToken(http.HandlerFunc(userDeleteUserHandleFunc))))
	router.Handle("/markRead.html", requireLogin(requireCSRFToken(http.HandlerFunc(userMarkReadHandleFunc))))
	router.Handle("/deleteSession.html", requireLogin(requireCSRFToken(http.HandlerFunc(userDeleteSessionHandleFunc))))
	router.Handle("/emailSettings.html", requireLogin(requireCSRFToken(http.HandlerFunc(userEmailSettingsHandleFunc))))
}

func userHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	u, err := database.GetUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	inv, err := database.GetInvitations(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	token, err := newCSRFToken(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	tokens, err := authtoken.GetAuthtokenOfUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	currentToken := ""
	for _, c := range r.Cookies() {
		if c.Name == config.CookieLogin {
			currentToken = c.Value
		}
	}

	sessions := make([]sessionData, 0, len(tokens))
	for i := range tokens {
		sessions = append(sessions, sessionData{
			ID:         tokens[i].ID,
			ValidUntil: tokens[i].ValidUntil.Format(time.RFC822),
			Current:    tokens[i].ID == currentToken,
		})
	}

	hasAvatar, err := database.HasAvatar(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	td := templateUserData{
		ServerPath:              config.ServerPath,
		ForumName:               config.ForumName,
		User:                    user,
		Comment:                 formatPost(u.Comment),
		CommentUnescaped:        u.Comment,
		HasComment:              u.Comment != "",
		IsAdmin:                 u.Admin,
		CanInvite:               (config.InvitationUser) || (config.InvitationAdmin && u.Admin),
		LastSeen:                u.LastSeen.Format(time.RFC822),
		Invitations:             inv,
		Sessions:                sessions,
		HasAvatar:               hasAvatar,
		Email:                   u.Email,
		EmailNotifications:      u.EmailNotifications,
		ServerPrefix:            config.ServerPrefix,
		CreateInvitationMessage: config.CreateInvitationMessage,
		Token:                   token,
		Translation:             GetDefaultTranslation(),
	}

	err = userTemplate.Execute(rw, td)
	if err != nil {
		log.Println("Error executing user template:", err)
	}
}

func userChangeCommentHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	err := r.ParseForm()
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	q := r.Form
	comment := q.Get("comment") // Empty comment is allowed

	err = database.SetComment(user, comment)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	err = database.ModifyLastSeen(user)
	if err != nil {
		log.Println("Can not modify last seen:", err)
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/user.html#comment", config.ServerPath), http.StatusFound)
}

func userAddInvitationHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	err := r.ParseForm()
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	isAdmin, err := database.IsAdmin(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	if (config.InvitationUser) || (config.InvitationAdmin && isAdmin) {
		_, err = database.AddInvitation(user)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}

		http.Redirect(rw, r, fmt.Sprintf("%s/user.html#inv", config.ServerPath), http.StatusFound)
		return
	}
	rw.WriteHeader(http.StatusForbidden)
}

func userDeleteInvitationHandleFunc(rw http.ResponseWriter, r *http.Request) {
	t := GetDefaultTranslation()
	_, user := authFromContext(r.Context())

	q := r.PostForm
	id := q.Get("id")
	if id == "" {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(t.InvalidRequest))
		return
	}

	test, err := database.TestInvitation(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	if !test {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(t.InvalidRequest))
		return
	}

	u, err := database.GetInvitationCreator(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	if u != user {
		rw.WriteHeader(http.StatusUnauthorized)
		rw.Write([]byte(t.InvalidRequest))
		return
	}

	err = database.RemoveInvitation(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	http.Redirect(rw, r, fmt.Sprintf("%s/user.html#inv", config.ServerPath), http.StatusFound)
}

func userChangePasswordHandleFunc(rw http.ResponseWriter, r *http.Request) {
	t := GetDefaultTranslation()
	_, user := authFromContext(r.Context())

	err := r.ParseForm()
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	q := r.Form
	old := q.Get("old")
	if old == "" {
		rw.WriteHeader(http.StatusUnauthorized)
		rw.Write([]byte(t.InvalidRequest))
		return
	}

	new := q.Get("new")
	if len(new) < config.LengthPassword {
		rw.WriteHeader(http.StatusUnauthorized)
		rw.Write([]byte(fmt.Sprintf(t.PasswortTooShort, config.LengthPassword)))
		return
	}

	ok, err := database.VerifyUser(user, old)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	if !ok {
		rw.WriteHeader(http.StatusUnauthorized)
		rw.Write([]byte(t.OldPasswordWrong))
		return
	}

	err = database.EditPassword(user, new)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	_, err = authtoken.DeleteUserToken(user)
	if err != nil {
		log.Printf("Can not delete auth tokens for '%s' after password change: %s", user, err.Error())
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/user.html", config.ServerPath), http.StatusFound)
}

func userDeleteUserHandleFunc(rw http.ResponseWriter, r *http.Request) {
	t := GetDefaultTranslation()
	_, user := authFromContext(r.Context())

	q := r.PostForm
	name := q.Get("user")
	if name != user {
		rw.WriteHeader(http.StatusUnauthorized)
		rw.Write([]byte(t.InvalidRequest))
		return
	}

	// Needed for deletion later
	topics, err := database.GetTopicsByUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	posts, err := database.GetPostsByUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	userfiles, err := files.GetFilesForUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	// Add events
	// Some might be anonymised or deleted later - that is ok
	e := make([]events.Event, 0, len(posts)+len(userfiles))

	for i := range posts {
		e = append(e, events.Event{
			Type:  EventPostDeleted,
			User:  user,
			Topic: posts[i].TopicID,
			Date:  posts[i].Time,
		})
	}

	for i := range userfiles {
		e = append(e, events.Event{
			Type:  EventFileDeleted,
			User:  user,
			Topic: userfiles[i].Topic,
			Date:  userfiles[i].Date,
		})
	}

	err = events.SaveEvents(e)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	// Now delete user
	count, err := database.DeleteUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	c, err := accesstimes.DeleteUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	count += c

	c, err = files.DeleteUserFiles(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	count += c

	c, err = events.AnonymiseUserEvents(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	count += c

	for i := range topics {
		c, err = files.DeleteTopicFiles(topics[i].ID)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		count += c

		c, err = events.DeleteTopicEvents(topics[i].ID)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		count += c
	}

	deletionEvent := events.Event{
		Type:  EventUserDeleted,
		User:  user,
		Topic: eventAdminPseudoTopic,
		Date:  time.Now(),
	}

	c, err = authtoken.DeleteUserToken(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	count += c

	err = database.DeleteAvatar(user)
	if err != nil {
		log.Printf("Can not delete avatar of '%s': %s", user, err.Error())
	}

	err = database.DeletePasswordResetOfUser(user)
	if err != nil {
		log.Printf("Can not delete password reset tokens of '%s': %s", user, err.Error())
	}

	_, err = events.SaveEvent(deletionEvent)
	if err != nil {
		log.Printf("Can not save event %+v: %s", deletionEvent, err.Error())
	}

	RemoveCookies(r, rw)
	rw.Write([]byte(fmt.Sprintf("%s: %s\n%s: %d\n", t.User, name, t.Deleted, count)))
}

func userMarkReadHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	exists, err := database.UserExists(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	if !exists {
		http.Redirect(rw, r, fmt.Sprintf("%s/login.html", config.ServerPath), http.StatusFound)
		return
	}

	topics, err := database.GetTopics()
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	now := time.Now()

	for i := range topics {
		accesstimes.SaveTime(user, topics[i].ID, now)
	}

	err = database.ModifyLastSeen(user)
	if err != nil {
		log.Println("Can not modify last seen:", err)
	}

	accesstimes.WaitWrite()

	http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
}

func userDeleteSessionHandleFunc(rw http.ResponseWriter, r *http.Request) {
	t := GetDefaultTranslation()
	_, user := authFromContext(r.Context())

	q := r.PostForm
	id := q.Get("id")
	if id == "" {
		rw.WriteHeader(http.StatusBadRequest)
		rw.Write([]byte(t.InvalidRequest))
		return
	}

	tokens, err := authtoken.GetAuthtokenOfUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	own := false
	for i := range tokens {
		if tokens[i].ID == id {
			own = true
			break
		}
	}
	if !own {
		rw.WriteHeader(http.StatusForbidden)
		rw.Write([]byte(t.InvalidRequest))
		return
	}

	err = authtoken.DeleteToken(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/user.html#sessions", config.ServerPath), http.StatusFound)
}

func userEmailSettingsHandleFunc(rw http.ResponseWriter, r *http.Request) {
	t := GetDefaultTranslation()
	_, user := authFromContext(r.Context())

	err := r.ParseForm()
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	q := r.Form
	email := strings.TrimSpace(q.Get("email"))
	enabled := q.Get("emailnotifications") == "1"

	// An empty address disables email delivery; anything else must be a
	// single valid address, so a typo cannot silently disable notifications
	// and the password reset channel.
	if email != "" {
		if _, err := mail.ParseAddress(email); err != nil {
			rw.WriteHeader(http.StatusBadRequest)
			rw.Write([]byte(t.EmailInvalid))
			return
		}
	}

	err = database.SetEmail(user, email)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	err = database.SetEmailNotifications(user, enabled)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/user.html#email", config.ServerPath), http.StatusFound)
}
