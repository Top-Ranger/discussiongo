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
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Top-Ranger/discussiongo/database"
)

const searchResultLimit = 50

type templateSearchData struct {
	ServerPath  string
	ForumName   string
	LoggedIn    bool
	User        string
	IsAdmin     bool
	Query       string
	Topics      []topicData
	Posts       []postData
	HasNew      bool
	Token       string
	Translation Translation
}

var (
	searchTemplate *template.Template
)

func init() {
	var err error

	searchTemplate, err = template.New("search").Funcs(evenOddFuncMap).ParseFS(templateFiles, "template/search.html")
	if err != nil {
		panic(err)
	}

	router.Handle("/search.html", requireReadAccess(http.HandlerFunc(searchHandleFunc)))
}

func searchHandleFunc(rw http.ResponseWriter, r *http.Request) {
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

	query := strings.TrimSpace(r.URL.Query().Get("q"))

	td := templateSearchData{
		ServerPath:  config.ServerPath,
		ForumName:   config.ForumName,
		LoggedIn:    loggedIn,
		User:        user,
		IsAdmin:     isAdmin,
		Query:       query,
		Topics:      make([]topicData, 0),
		Posts:       make([]postData, 0),
		Translation: GetDefaultTranslation(),
	}

	if loggedIn {
		token, err := newCSRFToken(user)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		td.Token = token
	}

	if query != "" {
		topics, err := database.SearchTopics(query)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		for i := range topics {
			td.Topics = append(td.Topics, topicData{
				ID:       topics[i].ID,
				Name:     topics[i].Name,
				Modified: topics[i].LastModified.Format(time.RFC822),
				Creator:  topics[i].Creator,
				Closed:   topics[i].Closed,
				Pinned:   topics[i].Pinned,
				Watched:  true,
			})
		}

		posts, err := database.SearchPosts(query, searchResultLimit)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			blindError(rw, r, err)
			return
		}
		for i := range posts {
			pd := postData{
				ID:         posts[i].ID,
				TID:        posts[i].TopicID,
				TName:      posts[i].TopicName,
				Content:    formatPost(posts[i].Content),
				RawContent: posts[i].Content,
				Date:       posts[i].Time.Format(time.RFC822),
				Creator:    posts[i].Poster,
				Edited:     posts[i].Edited,
			}
			if posts[i].Edited {
				pd.EditedDate = posts[i].EditedTime.Format(time.RFC822)
			}
			td.Posts = append(td.Posts, pd)
		}
	}

	err := searchTemplate.ExecuteTemplate(rw, "search.html", td)
	if err != nil {
		log.Println("Error executing search template:", err)
	}
}
