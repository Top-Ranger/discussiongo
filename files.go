// SPDX-License-Identifier: Apache-2.0
// Copyright 2021,2022,2024 Marcus Soll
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
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/Top-Ranger/discussiongo/database"
	"github.com/Top-Ranger/discussiongo/events"
	"github.com/Top-Ranger/discussiongo/files"
)

func init() {
	router.Handle("/postFile.html", requireLogin(requireCSRFToken(http.HandlerFunc(saveFileHandleFunc))))
	router.Handle("/getFile.html", requireReadAccess(http.HandlerFunc(getFileHandleFunc)))
	router.Handle("/deleteFile.html", requireLogin(requireCSRFToken(http.HandlerFunc(deleteFileHandleFunc))))
}

func saveFileHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	isAdmin, err := database.IsAdmin(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(err.Error()))
		return
	}

	canUpload := config.EnableFileUpload || (config.EnableFileUploadAdmin && isAdmin)

	if !canUpload {
		rw.WriteHeader(http.StatusForbidden)
		return
	}

	err = r.ParseMultipartForm(int64(config.FileMaxMB) * 1000000)
	if err != nil {
		rw.WriteHeader(http.StatusBadRequest)
		rw.Write([]byte(err.Error()))
		return
	}

	topic := r.Form.Get("topic")

	topicData, err := database.GetTopic(topic)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(err.Error()))
		return
	}
	if topicData.Closed {
		tl := GetDefaultTranslation()
		rw.WriteHeader(http.StatusBadRequest)
		rw.Write([]byte(tl.Closed))
		return

	}

	fileReader, meta, err := r.FormFile("file")
	if err != nil {
		rw.WriteHeader(http.StatusBadRequest)
		rw.Write([]byte(err.Error()))
		return
	}

	if meta.Size > int64(config.FileMaxMB)*1000000 {
		tl := GetDefaultTranslation()
		rw.WriteHeader(http.StatusBadRequest)
		rw.Write([]byte(tl.FileTooLarge))
		return
	}

	b, err := io.ReadAll(fileReader)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(err.Error()))
		return
	}

	f := files.File{
		Name:  meta.Filename,
		User:  user,
		Topic: topic,
		Data:  b,
	}

	fileID, err := files.SaveFile(f)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(err.Error()))
		return
	}

	err = database.ModifyLastSeen(user)
	if err != nil {
		log.Println("Can not modify last seen:", err)
	}

	err = database.TopicModifyTime(topic)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(err.Error()))
		return
	}

	database.SetLastUpdateTopicPost()

	http.Redirect(rw, r, fmt.Sprintf("%s/topic.html?id=%s#file%s", config.ServerPath, topic, fileID), http.StatusFound)
}

// File kinds as classified by sniffFileKind.
const (
	fileKindImage = "image"
	fileKindPDF   = "pdf"
	fileKindOther = "other"
)

// sniffLen is the number of leading bytes used for content type detection.
const sniffLen = 512

// sniffFileKind classifies file content by its magic bytes.
// Only raster images and PDFs are treated as previewable; everything else
// (including SVG, HTML or scripts) is classified as fileKindOther.
func sniffFileKind(data []byte) string {
	sniff := data
	if len(sniff) > sniffLen {
		sniff = sniff[:sniffLen]
	}
	contentType := http.DetectContentType(sniff)
	switch {
	case contentType == "application/pdf":
		return fileKindPDF
	case strings.HasPrefix(contentType, "image/") && contentType != "image/svg+xml":
		return fileKindImage
	default:
		return fileKindOther
	}
}

// sanitizeFileName removes characters that are dangerous inside a
// Content-Disposition header value.
func sanitizeFileName(name string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '"', ';', '\r', '\n', '\\':
			return '_'
		}
		return r
	}, name)
}

// setFileResponseHeaders sets safe response headers for a user uploaded file.
// The content type is derived from the file content (never from the file name)
// and sniffing is disabled, so active content can never be rendered inline.
// Only raster images and PDFs are served inline; everything else is forced to
// download as application/octet-stream.
func setFileResponseHeaders(h http.Header, data []byte, name string) {
	sniff := data
	if len(sniff) > sniffLen {
		sniff = sniff[:sniffLen]
	}
	contentType := http.DetectContentType(sniff)
	kind := sniffFileKind(data)
	h.Set("X-Content-Type-Options", "nosniff")
	switch kind {
	case fileKindPDF, fileKindImage:
		h.Set("Content-Type", contentType)
		if kind == fileKindImage {
			h.Set("Content-Security-Policy", "sandbox")
		}
		h.Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", sanitizeFileName(name)))
	default:
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", sanitizeFileName(name)))
	}
}

func getFileHandleFunc(rw http.ResponseWriter, r *http.Request) {
	loggedIn, user := authFromContext(r.Context())

	if loggedIn {
		var err error
		_, err = database.IsAdmin(user)
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			rw.Write([]byte(err.Error()))
			return
		}
	}

	q := r.URL.Query()
	id := q.Get("id")
	if id == "" {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	f, err := files.GetFile(id)

	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(err.Error()))
		return
	}

	setFileResponseHeaders(rw.Header(), f.Data, f.Name)

	rw.WriteHeader(http.StatusOK)
	rw.Write(f.Data)
}

func deleteFileHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	isAdmin, err := database.IsAdmin(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(err.Error()))
		return
	}

	q := r.URL.Query()
	id := q.Get("id")
	if id == "" {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	f, err := files.GetFileMetadata(id)
	if err != nil {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	if !isAdmin && user != f.User {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	err = files.DeleteFile(id)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(err.Error()))
		return
	}

	_, err = events.SaveEvent(events.Event{
		Type:  EventFileDeleted,
		User:  user,
		Topic: f.Topic,
		Date:  f.Date,
	})
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		rw.Write([]byte(err.Error()))
		return
	}

	err = database.ModifyLastSeen(user)
	if err != nil {
		log.Println("Can not modify last seen:", err)
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
}
