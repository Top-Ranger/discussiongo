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
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"

	"github.com/Top-Ranger/discussiongo/files"
)

type templatePDFViewerData struct {
	ServerPath       string
	PageLimitMessage string
}

var (
	pdfViewerTemplate *template.Template
)

func init() {
	var err error

	pdfViewerTemplate, err = template.New("pdfviewer").ParseFS(templateFiles, "template/pdfviewer.html")
	if err != nil {
		panic(err)
	}

	router.Handle("/pdfviewer.html", requireReadAccess(http.HandlerFunc(pdfViewerHandleFunc)))
}

func pdfViewerHandleFunc(rw http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := q.Get("id")

	// File IDs are numeric; reject everything else before touching the database.
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		http.Redirect(rw, r, fmt.Sprintf("%s/", config.ServerPath), http.StatusFound)
		return
	}

	f, err := files.GetFile(id)
	if err != nil {
		rw.WriteHeader(http.StatusNotFound)
		return
	}

	// Only render actual PDFs with the viewer.
	if sniffFileKind(f.Data) != fileKindPDF {
		rw.WriteHeader(http.StatusNotFound)
		return
	}

	// The viewer only needs its own scripts/styles, the PDF data and the
	// locally served PDF.js worker. PDF content itself is only ever painted
	// onto a canvas, never inserted into the DOM.
	rw.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self' data: blob:; worker-src 'self' blob:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
	rw.Header().Set("X-Content-Type-Options", "nosniff")

	err = pdfViewerTemplate.ExecuteTemplate(rw, "pdfviewer.html", templatePDFViewerData{
		ServerPath:       config.ServerPath,
		PageLimitMessage: GetDefaultTranslation().PDFPreviewPageLimit,
	})
	if err != nil {
		log.Println("Error executing pdfviewer template:", err)
	}
}
