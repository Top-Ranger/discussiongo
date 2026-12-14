// SPDX-License-Identifier: Apache-2.0
// Copyright 2020,2021,2022,2024 Marcus Soll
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
	"bytes"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Top-Ranger/discussiongo/accesstimes"
	"github.com/Top-Ranger/discussiongo/database"
	"github.com/Top-Ranger/discussiongo/events"
	"github.com/Top-Ranger/discussiongo/files"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"

	"github.com/microcosm-cc/bluemonday"
)

type templatePostData struct {
	ServerPath        string
	ServerPrefix      string
	ForumName         string
	LoggedIn          bool
	User              string
	IsAdmin           bool
	Topic             string
	TopicID           string
	Closed            bool
	CanClose          bool
	Pinned            bool
	CanRename         bool
	HasNew            bool
	CanSaveFiles      bool
	CurrentUpdate     int64
	Timeline          []timelineData
	Token             string
	FileUploadMessage string
	Translation       Translation
}

type timelineData struct {
	Time  time.Time
	Post  *postData
	File  *fileData
	Event *eventData
}

type postData struct {
	ID         string
	TID        string
	TName      string
	Content    template.HTML
	RawContent string
	Date       string
	Creator    string
	New        bool
	CanDelete  bool
	CanEdit    bool
	Edited     bool
	EditedDate string
	Reactions  int
	Reacted    bool
}

type fileData struct {
	ID        string
	Name      string
	User      string
	Topic     string
	Date      string
	CanDelete bool
	New       bool
	Size      string
	Kind      string
}

var (
	postTemplate  *template.Template
	policy        *bluemonday.Policy
	mentionRegexp = regexp.MustCompile(`@([A-Za-z0-9_.\-]+)`)

	// Per-user rate limit for the markdown preview endpoint (5 requests per
	// second, burst 5) so it cannot be used to burn CPU and memory.
	formattedPostPerUser = newKeyRateLimiter(5, 5)
)

func init() {
	var err error

	policy = bluemonday.NewPolicy()
	policy.AllowElements("a", "b", "blockquote", "br", "caption", "code", "del", "em", "h1", "h2", "h3", "h4", "h5", "h6", "hr", "i", "ins", "kbd", "mark", "p", "pre", "q", "s", "samp", "strong", "sub", "sup", "u")
	policy.AllowAttrs("disabled", "type", "checked").OnElements("input")
	policy.AllowLists()
	policy.AllowStandardURLs()
	policy.AllowAttrs("href").OnElements("a")
	policy.AllowAttrs("class").OnElements("code")
	policy.RequireNoReferrerOnLinks(true)
	policy.AllowTables()
	policy.AddTargetBlankToFullyQualifiedLinks(true)
	policy.RequireNoFollowOnFullyQualifiedLinks(true)

	postTemplate, err = template.New("posts").Funcs(evenOddFuncMap).ParseFS(templateFiles, "template/posts.html")
	if err != nil {
		panic(err)
	}

	router.Handle("/topic.html", requireReadAccess(http.HandlerFunc(postHandleFunc)))
	router.Handle("/newPost.html", requireLogin(requireCSRFToken(http.HandlerFunc(newPostHandleFunc))))
	router.Handle("/deletePost.html", requireLogin(requireCSRFToken(http.HandlerFunc(deletePostHandleFunc))))
	router.Handle("/editPost.html", requireLogin(requireCSRFToken(http.HandlerFunc(editPostHandleFunc))))
	router.Handle("/reactPost.html", requireLogin(requireCSRFToken(http.HandlerFunc(reactPostHandleFunc))))
	router.Handle("/getFormattedPost/", requireLogin(requireCSRFToken(http.HandlerFunc(getFormattedPostHandleFunc))))
}

func formatPost(s string) template.HTML {
	s = mentionRegexp.ReplaceAllString(s, "[@$1]("+config.ServerPath+"/profile.html?user=$1)")
	var buf bytes.Buffer
	md := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(html.WithHardWraps()))
	err := md.Convert([]byte(s), &buf)
	if err != nil {
		return template.HTML(policy.Sanitize(fmt.Sprintf("Error rendering markdown: %s", err.Error())))
	}
	return template.HTML(policy.SanitizeBytes(buf.Bytes()))
}

func postHandleFunc(rw http.ResponseWriter, r *http.Request) {
	loggedIn, user := authFromContext(r.Context())

	isAdmin := false
	if loggedIn {
		var err error
		isAdmin, err = database.IsAdmin(user)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
	}

	q := r.URL.Query()
	id := q.Get("id")
	if id == "" {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	topic, err := database.GetTopic(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	posts, err := database.GetPosts(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	fs, err := files.GetFileMetadataOfTopic(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	events, err := events.GetEventsOfTopic(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	td := templatePostData{
		ServerPath:        config.ServerPath,
		ServerPrefix:      config.ServerPrefix,
		ForumName:         config.ForumName,
		LoggedIn:          loggedIn,
		User:              user,
		IsAdmin:           isAdmin,
		Topic:             topic.Name,
		TopicID:           id,
		Closed:            topic.Closed,
		CanClose:          ((loggedIn && config.EveryoneCanCloseAndOpenTopics) || isAdmin || user == topic.Creator),
		Pinned:            topic.Pinned,
		CanRename:         (isAdmin || user == topic.Creator),
		HasNew:            false,
		CanSaveFiles:      config.EnableFileUpload || (isAdmin && config.EnableFileUploadAdmin),
		CurrentUpdate:     database.GetLastUpdateTopicPost(),
		Timeline:          make([]timelineData, 0, len(posts)+len(fs)+len(events)),
		FileUploadMessage: config.FileUploadMessage,
		Translation:       GetDefaultTranslation(),
	}

	var lastUpdate time.Time

	if loggedIn {
		token, err := newCSRFToken(user)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		td.Token = token

		u, err := database.GetUser(user)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		l, err := accesstimes.GetTimes(u.Name, []string{topic.ID})
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		lastUpdate = l[0]

		err = accesstimes.SaveTime(user, topic.ID, time.Now())
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
	}

	for i := range posts {
		p := postData{
			ID:         posts[i].ID,
			TID:        posts[i].TopicID,
			TName:      "unimportant",
			Content:    formatPost(posts[i].Content),
			RawContent: posts[i].Content,
			Date:       posts[i].Time.Format(time.RFC822),
			Creator:    posts[i].Poster,
			New:        false,
			CanDelete:  (isAdmin || user == posts[i].Poster),
			CanEdit:    (isAdmin || user == posts[i].Poster),
			Edited:     posts[i].Edited,
		}
		if posts[i].Edited {
			p.EditedDate = posts[i].EditedTime.Format(time.RFC822)
		}
		if loggedIn {
			if lastUpdate.Before(posts[i].Time) {
				p.New = true
				td.HasNew = true
			}
			count, reacted, err := database.GetReactions(posts[i].ID, user)
			if err != nil {
				rw.WriteHeader(http.StatusInternalServerError)
				blindError(rw, r, err)
				return
			}
			p.Reactions = count
			p.Reacted = reacted
		}
		td.Timeline = append(td.Timeline, timelineData{
			Time: posts[i].Time,
			Post: &p,
		})
	}

	for i := range fs {
		f := fileData{
			ID:        fs[i].ID,
			Name:      fs[i].Name,
			User:      fs[i].User,
			Date:      fs[i].Date.Format(time.RFC822),
			CanDelete: (isAdmin || user == fs[i].User),
			New:       false,
			Size:      fileLengthToString(int(fs[i].Length)),
			Kind:      sniffFileKind(fs[i].Sniff),
		}
		if loggedIn {
			if lastUpdate.Before(fs[i].Date) {
				f.New = true
				td.HasNew = true
			}
		}
		td.Timeline = append(td.Timeline, timelineData{
			Time: fs[i].Date,
			File: &f,
		})
	}

	for i := range events {
		e := eventToEventData(events[i])
		if loggedIn {
			if lastUpdate.Before(events[i].Date) {
				e.New = true
				td.HasNew = true
			}
		}
		td.Timeline = append(td.Timeline, timelineData{
			Time:  events[i].Date,
			Event: &e,
		})
	}

	sort.Slice(td.Timeline, func(i, j int) bool { return td.Timeline[i].Time.Before(td.Timeline[j].Time) })

	err = postTemplate.ExecuteTemplate(rw, "posts.html", td)
	if err != nil {
		log.Println("Error executing post template:", err)
	}
}

func newPostHandleFunc(rw http.ResponseWriter, r *http.Request) {
	t := GetDefaultTranslation()
	_, user := authFromContext(r.Context())

	err := r.ParseForm()
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	q := r.Form
	post := q.Get("post")
	if len(strings.TrimSpace(post)) == 0 {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	id := q.Get("tid")
	if id == "" {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	topic, err := database.GetTopic(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	if topic.Closed {
		rw.WriteHeader(http.StatusForbidden)
		rw.Write([]byte(t.TopicIsClosed))
		return
	}

	postID, err := database.AddPost(id, user, post)
	if err != nil {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	err = database.ModifyLastSeen(user)
	if err != nil {
		log.Println("Can not modify last seen:", err)
	}

	err = database.TopicModifyTime(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	notifyWatchersOfNewPost(id, topic.Name, postID, user, post)

	http.Redirect(rw, r, fmt.Sprintf("%s/topic.html?id=%s#post%s", config.ServerPath, id, postID), http.StatusFound)
}

func deletePostHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	isAdmin, err := database.IsAdmin(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	q := r.PostForm
	id := q.Get("id")
	if id == "" {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	tid := q.Get("tid")
	if tid == "" {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	post, err := database.GetSinglePost(id)
	if err != nil {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	if !isAdmin && user != post.Poster {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	err = database.DeletePost(tid, id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	_, err = events.SaveEvent(events.Event{
		Type:  EventPostDeleted,
		User:  user,
		Topic: post.TopicID,
		Date:  post.Time,
	})

	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	err = database.ModifyLastSeen(user)
	if err != nil {
		log.Println("Can not modify last seen:", err)
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/topic.html?id=%s", config.ServerPath, tid), http.StatusFound)
}

func editPostHandleFunc(rw http.ResponseWriter, r *http.Request) {
	t := GetDefaultTranslation()
	_, user := authFromContext(r.Context())

	isAdmin, err := database.IsAdmin(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	err = r.ParseForm()
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	q := r.Form
	id := q.Get("id")
	tid := q.Get("tid")
	post := q.Get("post")
	if id == "" || tid == "" || len(strings.TrimSpace(post)) == 0 {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	existing, err := database.GetSinglePost(id)
	if err != nil || existing.TopicID != tid {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	if !isAdmin && user != existing.Poster {
		rw.WriteHeader(http.StatusForbidden)
		return
	}

	topic, err := database.GetTopic(tid)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	if topic.Closed {
		rw.WriteHeader(http.StatusForbidden)
		rw.Write([]byte(t.TopicIsClosed))
		return
	}

	err = database.EditPost(tid, id, post)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	err = database.ModifyLastSeen(user)
	if err != nil {
		log.Println("Can not modify last seen:", err)
	}

	err = database.TopicModifyTime(tid)
	if err != nil {
		log.Println("Can not modify topic time:", err)
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/topic.html?id=%s#post%s", config.ServerPath, tid, id), http.StatusFound)
}

func reactPostHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	q := r.PostForm
	id := q.Get("id")
	tid := q.Get("tid")
	if id == "" || tid == "" {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	_, err := database.GetSinglePost(id)
	if err != nil {
		http.Redirect(rw, r, fmt.Sprintf("%s/topic.html?id=%s", config.ServerPath, tid), http.StatusFound)
		return
	}

	_, err = database.ToggleReaction(id, user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	err = database.ModifyLastSeen(user)
	if err != nil {
		log.Println("Can not modify last seen:", err)
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/topic.html?id=%s#post%s", config.ServerPath, tid, id), http.StatusFound)
}

func getFormattedPostHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	if !formattedPostPerUser.allow(user) {
		rw.WriteHeader(http.StatusTooManyRequests)
		return
	}

	err := r.ParseMultipartForm(10000000) // 10 MB
	if err != nil {
		rw.WriteHeader(http.StatusBadRequest)
		blindError(rw, r, err)
		return
	}

	q := r.Form

	post := q.Get("post")
	if post == "" {
		rw.WriteHeader(http.StatusBadRequest)
		return
	}

	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	rw.Write([]byte(formatPost(post)))
}

func fileLengthToString(length int) string {
	size := float64(length)
	size /= 1000
	if size < 0.01 {
		// Return small value for readability
		return "0.01 KB"
	}
	if size > 1000 {
		size /= 1000
		return fmt.Sprintf("%.2f MB", size)
	}
	return fmt.Sprintf("%.2f KB", size)
}
