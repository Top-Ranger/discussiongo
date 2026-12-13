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
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
)

type configData struct {
	Language                      string
	CanRegister                   bool
	CanReadWithoutRegister        bool
	Address                       string
	InvitationAdmin               bool
	InvitationUser                bool
	ServerPrefix                  string
	ServerPath                    string
	CookieLanguage                string
	CookieLogin                   string
	CookieMinutes                 int
	LengthPassword                int
	CreateInvitationMessage       string
	ForumName                     string
	LogFailedLogin                bool
	EnableFileUpload              bool
	EnableFileUploadAdmin         bool
	FileMaxMB                     int
	FileUploadMessage             string
	AdminEventDuration            string
	EveryoneCanCloseAndOpenTopics bool
	InsecureAllowCookiesOverHTTP  bool
	CSRFTokenMinutes              int
	SMTPHost                      string
	SMTPPort                      int
	SMTPFrom                      string
	SMTPTLSMode                   string // "starttls" (default) or "tls" (implicit TLS, e.g. port 465)
	EmailSubjectPrefix            string
	EmailRateLimitMinutes         int
	CredentialsPath               string

	// Deprecated: moved to the credentials file (see CredentialsPath). Only used as fallback.
	DatabaseConfig                string
	SMTPUser                      string
	SMTPPassword                  string
}

// credentialsData holds secrets loaded from a separate credentials file,
// so that config.json can be shared/published without credentials.
type credentialsData struct {
	DatabaseConfig string
	SMTPUser       string
	SMTPPassword   string
}

var config = configData{}
var credentials = credentialsData{}
var authentificationDuration = 0 * time.Minute
var csrfTokenDuration = 60 * time.Minute

func init() {
	c, err := loadConfig("./config.json")
	if err != nil {
		panic(err)
	}
	config = c

	creds, err := loadCredentials(c.CredentialsPath)
	if err != nil {
		// Fallback to deprecated fields in config.json
		log.Println("Can not load credentials file, falling back to deprecated config.json fields:", err)
		creds = credentialsData{
			DatabaseConfig: c.DatabaseConfig,
			SMTPUser:       c.SMTPUser,
			SMTPPassword:   c.SMTPPassword,
		}
	}
	credentials = creds
	authentificationDuration = time.Duration(c.CookieMinutes) * time.Minute
	if c.CSRFTokenMinutes > 0 {
		csrfTokenDuration = time.Duration(c.CSRFTokenMinutes) * time.Minute
	}
}

// loadCredentials loads the credentials file. If path is empty, "./credentials.json" is used.
func loadCredentials(path string) (credentialsData, error) {
	if path == "" {
		path = "./credentials.json"
	}
	log.Println("Loading credentials from", path)
	b, err := os.ReadFile(path)
	if err != nil {
		return credentialsData{}, errors.New(fmt.Sprintln("Can not read credentials file:", err))
	}

	c := credentialsData{}
	err = json.Unmarshal(b, &c)
	if err != nil {
		return credentialsData{}, errors.New(fmt.Sprintln("Error while parsing credentials file:", err))
	}
	return c, nil
}

func loadConfig(path string) (configData, error) {
	log.Println("Loading config")
	b, err := os.ReadFile(path)
	if err != nil {
		return configData{}, errors.New(fmt.Sprintln("Can not read config.json:", err))
	}

	c := configData{}
	err = json.Unmarshal(b, &c)
	if err != nil {
		return configData{}, errors.New(fmt.Sprintln("Error while parsing config.json:", err))
	}

	if c.EnableFileUpload && !c.EnableFileUploadAdmin {
		return configData{}, errors.New("EnableFileUpload overwrites EnableFileUploadAdmin")
	}

	if c.FileMaxMB <= 0 {
		return configData{}, errors.New("FileMaxMB must be a positive number")
	}

	if c.EmailRateLimitMinutes <= 0 {
		c.EmailRateLimitMinutes = 60
	}
	if c.SMTPPort <= 0 {
		c.SMTPPort = 25
	}
	if c.SMTPTLSMode == "" {
		c.SMTPTLSMode = "starttls"
	}
	if c.SMTPTLSMode != "starttls" && c.SMTPTLSMode != "tls" {
		return configData{}, errors.New("SMTPTLSMode must be 'starttls' or 'tls'")
	}

	// sanity checks
	c.ServerPath = strings.TrimSuffix(c.ServerPath, "/")
	c.ServerPrefix = strings.TrimSuffix(c.ServerPrefix, "/")

	return c, nil
}
