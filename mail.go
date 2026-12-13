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
	"crypto/tls"
	"fmt"
	"log"
	"net/smtp"
	"time"

	"github.com/domodwyer/mailyak/v3"

	"github.com/Top-Ranger/discussiongo/database"
)

// emailConfigured reports whether SMTP is configured (SMTPHost set).
func emailConfigured() bool {
	return config.SMTPHost != "" && config.SMTPFrom != ""
}

// newMail builds a mailyak instance according to the SMTP config.
// SMTPTLSMode "tls" uses an implicit TLS connection (e.g. port 465),
// "starttls" (default) upgrades via STARTTLS if the server offers it.
func newMail() (*mailyak.MailYak, error) {
	host := fmt.Sprintf("%s:%d", config.SMTPHost, config.SMTPPort)

	var auth smtp.Auth
	if credentials.SMTPUser != "" {
		auth = smtp.PlainAuth("", credentials.SMTPUser, credentials.SMTPPassword, config.SMTPHost)
	}

	if config.SMTPTLSMode == "tls" {
		return mailyak.NewWithTLS(host, auth, &tls.Config{ServerName: config.SMTPHost})
	}
	return mailyak.New(host, auth), nil
}

// sendEmail sends a plain text email with the configured subject prefix.
func sendEmail(to, subject, body string) error {
	m, err := newMail()
	if err != nil {
		return err
	}
	m.To(to)
	m.From(config.SMTPFrom)
	m.Subject(config.EmailSubjectPrefix + subject)
	m.Plain().WriteString(body)
	return m.Send()
}

// notifyWatchersOfNewPost sends email notifications about a new post to all users who
// explicitly watch the topic, have notifications enabled and an email address set,
// and have not been emailed within the rate limit. Runs asynchronously.
func notifyWatchersOfNewPost(topicID, topicName, postID, poster, content string) {
	if !emailConfigured() {
		return
	}

	go func() {
		t := GetDefaultTranslation()
		users, err := database.GetAllUser()
		if err != nil {
			log.Println("email notification: can not get users:", err)
			return
		}

		link := fmt.Sprintf("%s%s/topic.html?id=%s#post%s", config.ServerPrefix, config.ServerPath, topicID, postID)
		subject := fmt.Sprintf(t.EmailNotificationSubject, topicName)
		excerpt := content
		if len(excerpt) > 200 {
			excerpt = excerpt[:200] + "..."
		}
		body := fmt.Sprintf(t.EmailNotificationBody, poster, topicName, excerpt, link)

		rateLimit := time.Duration(config.EmailRateLimitMinutes) * time.Minute
		now := time.Now()

		for i := range users {
			u := users[i]
			if u.Name == poster || !u.EmailNotifications || u.Email == "" {
				continue
			}
			watched, err := database.IsExplicitlyWatched(u.Name, topicID)
			if err != nil {
				log.Println("email notification: can not get watch state:", err)
				continue
			}
			if !watched {
				continue
			}
			if now.Sub(u.LastEmail) < rateLimit {
				continue
			}

			err = database.SetLastEmail(u.Name, now)
			if err != nil {
				log.Println("email notification: can not set last email time:", err)
				continue
			}

			go func(addr, subj, b string) {
				if err := sendEmail(addr, subj, b); err != nil {
					log.Println("email notification: can not send mail:", err)
				}
			}(u.Email, subject, body)
		}
	}()
}

// sendPasswordResetMail sends the password reset link to the user's email address.
func sendPasswordResetMail(email, user, token string) error {
	t := GetDefaultTranslation()
	link := fmt.Sprintf("%s%s/resetPassword.html?token=%s", config.ServerPrefix, config.ServerPath, token)
	subject := t.PasswordResetSubject
	body := fmt.Sprintf(t.PasswordResetBody, user, link)
	return sendEmail(email, subject, body)
}
