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
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"

	"github.com/Top-Ranger/discussiongo/database"
)

const avatarMaxBytes = 2 * 1000 * 1000 // 2 MB

var allowedAvatarTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
}

func init() {
	router.Handle("/getAvatar.html", requireReadAccess(http.HandlerFunc(getAvatarHandleFunc)))
	router.Handle("/uploadAvatar.html", requireLogin(requireCSRFToken(http.HandlerFunc(uploadAvatarHandleFunc))))
	router.Handle("/deleteAvatar.html", requireLogin(requireCSRFToken(http.HandlerFunc(deleteAvatarHandleFunc))))
}

// identiconSVG generates a deterministic 5x5 mirrored identicon SVG for a user name.
func identiconSVG(name string) string {
	h := sha256.Sum256([]byte(name))
	hue := int(h[0])<<8 | int(h[1])
	hue = hue % 360
	bg := fmt.Sprintf("hsl(%d, 45%%, 88%%)", hue)
	fg := fmt.Sprintf("hsl(%d, 60%%, 40%%)", hue)

	const size = 5
	cell := 20
	var cells string
	for y := 0; y < size; y++ {
		for x := 0; x < 3; x++ { // mirrored: only left half + middle column
			if h[2+y*3+x]&1 == 1 {
				cells += fmt.Sprintf(`<rect x="%d" y="%d" width="%d" height="%d" fill="%s"/>`, x*cell, y*cell, cell, cell, fg)
				mx := (size - 1 - x) * cell
				if mx != x*cell {
					cells += fmt.Sprintf(`<rect x="%d" y="%d" width="%d" height="%d" fill="%s"/>`, mx, y*cell, cell, cell, fg)
				}
			}
		}
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d"><rect width="%d" height="%d" fill="%s"/>%s</svg>`, size*cell, size*cell, size*cell, size*cell, bg, cells)
}

func getAvatarHandleFunc(rw http.ResponseWriter, r *http.Request) {
	user := r.URL.Query().Get("user")
	if user == "" {
		rw.WriteHeader(http.StatusBadRequest)
		return
	}

	exists, err := database.UserExists(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	if !exists {
		rw.WriteHeader(http.StatusNotFound)
		return
	}

	data, contentType, err := database.GetAvatar(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	if data == nil {
		rw.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		rw.Header().Set("Cache-Control", "public, max-age=3600")
		rw.Write([]byte(identiconSVG(user)))
		return
	}

	rw.Header().Set("Content-Type", contentType)
	rw.Header().Set("Cache-Control", "public, max-age=3600")
	rw.Write(data)
}

func uploadAvatarHandleFunc(rw http.ResponseWriter, r *http.Request) {
	t := GetDefaultTranslation()
	_, user := authFromContext(r.Context())

	err := r.ParseMultipartForm(avatarMaxBytes + 1000000)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	file, _, err := r.FormFile("avatar")
	if err != nil {
		http.Redirect(rw, r, fmt.Sprintf("%s/user.html#avatar", config.ServerPath), http.StatusFound)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, avatarMaxBytes+1))
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	if len(data) > avatarMaxBytes {
		rw.WriteHeader(http.StatusRequestEntityTooLarge)
		rw.Write([]byte(t.AvatarTooLarge))
		return
	}

	contentType := http.DetectContentType(data)
	if !allowedAvatarTypes[contentType] {
		rw.WriteHeader(http.StatusBadRequest)
		rw.Write([]byte(t.AvatarInvalidType))
		return
	}

	err = database.SetAvatar(user, data, contentType)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/user.html#avatar", config.ServerPath), http.StatusFound)
}

func deleteAvatarHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	err := database.DeleteAvatar(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	http.Redirect(rw, r, fmt.Sprintf("%s/user.html#avatar", config.ServerPath), http.StatusFound)
}
