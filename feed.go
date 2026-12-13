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
	"encoding/xml"
	"fmt"
	"net/http"
	"time"

	"github.com/Top-Ranger/discussiongo/database"
)

const feedEntryLimit = 50

type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	Xmlns   string      `xml:"xmlns,attr"`
	Title   string      `xml:"title"`
	ID      string      `xml:"id"`
	Updated string      `xml:"updated"`
	Link    atomLink    `xml:"link"`
	Entries []atomEntry `xml:"entry"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

type atomEntry struct {
	Title   string      `xml:"title"`
	ID      string      `xml:"id"`
	Updated string      `xml:"updated"`
	Link    atomLink    `xml:"link"`
	Author  atomAuthor  `xml:"author"`
	Content atomContent `xml:"content"`
}

type atomAuthor struct {
	Name string `xml:"name"`
}

type atomContent struct {
	Type string `xml:"type,attr"`
	Text string `xml:"chardata"`
}

func init() {
	router.Handle("/feed.xml", requireReadAccess(http.HandlerFunc(feedHandleFunc)))
}

func feedHandleFunc(rw http.ResponseWriter, r *http.Request) {
	posts, err := database.GetLatestPosts(feedEntryLimit)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	title := "DiscussionGo!"
	if config.ForumName != "" {
		title = config.ForumName + " - DiscussionGo!"
	}
	base := config.ServerPrefix + config.ServerPath

	feed := atomFeed{
		Xmlns:   "http://www.w3.org/2005/Atom",
		Title:   title,
		ID:      base + "/",
		Link:    atomLink{Rel: "self", Href: base + "/feed.xml"},
		Entries: make([]atomEntry, 0, len(posts)),
	}

	feed.Updated = time.Now().UTC().Format(time.RFC3339)

	for i := range posts {
		topicURL := fmt.Sprintf("%s/topic.html?id=%s", base, posts[i].TopicID)
		entry := atomEntry{
			Title:   posts[i].TopicName,
			ID:      fmt.Sprintf("%s#post%s", topicURL, posts[i].ID),
			Updated: posts[i].Time.UTC().Format(time.RFC3339),
			Link:    atomLink{Rel: "alternate", Href: topicURL + "#post" + posts[i].ID},
			Author:  atomAuthor{Name: posts[i].Poster},
			Content: atomContent{Type: "text", Text: posts[i].Content},
		}
		feed.Entries = append(feed.Entries, entry)
		if i == 0 {
			feed.Updated = entry.Updated
		}
	}

	data, err := xml.Marshal(feed)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	rw.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
	rw.Write([]byte(xml.Header))
	rw.Write(data)
}
