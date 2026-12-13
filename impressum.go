// SPDX-License-Identifier: Apache-2.0
// Copyright 2020,2021,2022 Marcus Soll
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
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"sync"

	"github.com/Top-Ranger/discussiongo/accesstimes"
	"github.com/Top-Ranger/discussiongo/authtoken"
	"github.com/Top-Ranger/discussiongo/database"
	"github.com/Top-Ranger/discussiongo/events"
	"github.com/Top-Ranger/discussiongo/files"
)

type impressumConfigStruct struct {
	ImpressumPath string
	DSGVOPath     string
}

type impressumStruct struct {
	Text        template.HTML
	ServerPath  string
	ForumName   string
	Translation Translation
}

// DSGVOExport represents all information needed for an export according toDSGVO Art. 15 / DSGVO Art. 20.
// It can then be marshalled e.g. to XMLS.
type DSGVOExport struct {
	XMLName        xml.Name `xml:"export"`
	User           database.User
	Topics         []database.Topic
	Posts          []database.Post
	Files          []files.File
	Events         []events.Event
	InvitedUser    []DSGVOExportInvitedUsers
	Invitations    []string
	TopicsLastRead []accesstimes.AccessTimes
	AuthToken      []authtoken.Authtoken
	WatchStates    []database.WatchState
	Reactions      []database.UserReaction
	Avatar         string
	NotExported    []string
}

// DSGVOExportInvitedUsers is a helper struct for DSGVOExport, which represents an invided user.
type DSGVOExportInvitedUsers struct {
	Username string
	Direct   bool
}

var (
	impressumConfig     = impressumConfigStruct{}
	impressum           = impressumStruct{}
	impressumTemplate   *template.Template
	dsgvo               = impressumStruct{}
	dsgvoTemplate       *template.Template
	completeDSGVOStruct = sync.Once{}
)

func init() {
	ic, err := loadImpressum("./impressum.json")
	if err != nil {
		panic(err)
	}

	impressumConfig = ic

	impressumTemplate, err = template.ParseFS(templateFiles, "template/impressum.html")
	if err != nil {
		panic(err)
	}

	dsgvoTemplate, err = template.ParseFS(templateFiles, "template/dsgvo.html")
	if err != nil {
		panic(err)
	}

	router.HandleFunc("/impressum.html", impressumHandleFunc)
	router.HandleFunc("/datenschutz.html", dsgvoHandleFunc)
	router.Handle("/dsgvoExport.xml", requireLogin(http.HandlerFunc(dsgvoExportHandleFunc)))
}

func funcCompleteDSGVOStruct() {
	t := GetDefaultTranslation()

	b, err := os.ReadFile(impressumConfig.ImpressumPath)
	if err != nil {
		panic(err)
	}
	impressum = impressumStruct{
		Text:        formatPost(string(b)),
		ServerPath:  config.ServerPath,
		ForumName:   config.ForumName,
		Translation: t,
	}

	b, err = os.ReadFile(impressumConfig.DSGVOPath)
	if err != nil {
		panic(err)
	}
	dsgvo = impressumStruct{
		Text:        formatPost(string(b)),
		ServerPath:  config.ServerPath,
		ForumName:   config.ForumName,
		Translation: t,
	}
}

func loadImpressum(path string) (impressumConfigStruct, error) {
	log.Println("Loading impressum")
	b, err := os.ReadFile(path)
	if err != nil {
		return impressumConfigStruct{}, errors.New(fmt.Sprintln("Can not read config.json:", err))
	}

	i := impressumConfigStruct{}
	err = json.Unmarshal(b, &i)
	if err != nil {
		return impressumConfigStruct{}, errors.New(fmt.Sprintln("Error while parsing config.json:", err))
	}

	return i, nil
}

func impressumHandleFunc(rw http.ResponseWriter, r *http.Request) {
	completeDSGVOStruct.Do(funcCompleteDSGVOStruct)

	rw.WriteHeader(http.StatusOK)
	err := impressumTemplate.Execute(rw, impressum)
	if err != nil {
		log.Println("Error executing impressum template:", err)
	}
}

func dsgvoHandleFunc(rw http.ResponseWriter, r *http.Request) {
	completeDSGVOStruct.Do(funcCompleteDSGVOStruct)

	rw.WriteHeader(http.StatusOK)
	err := dsgvoTemplate.Execute(rw, dsgvo)
	if err != nil {
		log.Println("Error executing dsgvo template:", err)
	}
}

func dsgvoExportHandleFunc(rw http.ResponseWriter, r *http.Request) {
	_, user := authFromContext(r.Context())

	dsgvo := DSGVOExport{}
	var err error

	dsgvo.User, err = database.GetUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	dsgvo.Topics, err = database.GetTopicsByUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	dsgvo.Posts, err = database.GetPostsByUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	dsgvo.Files, err = files.GetFilesForUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	dsgvo.Events, err = events.GetEventsOfUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	users, err := database.GetAllUser()
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	dsgvo.InvitedUser = make([]DSGVOExportInvitedUsers, 0, len(users))
	for i := range users {
		if users[i].InvidedBy == user {
			dsgvo.InvitedUser = append(dsgvo.InvitedUser, DSGVOExportInvitedUsers{Username: users[i].Name, Direct: users[i].InvitationDirect})
		}
	}

	dsgvo.Invitations, err = database.GetInvitations(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	dsgvo.TopicsLastRead, err = accesstimes.GetUserTimes(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	dsgvo.AuthToken, err = authtoken.GetAuthtokenOfUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	for i := range dsgvo.AuthToken {
		dsgvo.AuthToken[i].ID = "[blinded]"
	}

	dsgvo.WatchStates, err = database.GetWatchStatesOfUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	dsgvo.Reactions, err = database.GetReactionsOfUser(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	avatar, _, err := database.GetAvatar(user)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}
	if avatar != nil {
		dsgvo.Avatar = base64.StdEncoding.EncodeToString(avatar)
	}

	dsgvo.NotExported = []string{"hashed password; algorithm: Argon2id (time=1, memory=64*1024)", "salt for password hash", "password reset tokens (secrets)", "CSRF tokens (secrets)"}

	b, err := xml.MarshalIndent(&dsgvo, "", "\t")
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		blindError(rw, r, err)
		return
	}

	rw.Write([]byte(xml.Header))
	rw.Write(b)
}
