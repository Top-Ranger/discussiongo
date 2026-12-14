// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Marcus Soll
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"sync"
	"time"

	"github.com/Top-Ranger/discussiongo/database"
)

// emailConfigured reports whether SMTP is configured (SMTPHost set).
func emailConfigured() bool {
	return config.SMTPHost != "" && config.SMTPFrom != ""
}

// smtpTLSConfig returns the TLS configuration used for both implicit TLS and
// STARTTLS connections.
func smtpTLSConfig() *tls.Config {
	return &tls.Config{
		ServerName: config.SMTPHost,
		MinVersion: tls.VersionTLS12,
	}
}

// validateAddress parses an email address and returns it in a form safe to
// use in SMTP commands and headers. Rejects anything that is not exactly one
// valid address (guards against header injection through stored addresses).
func validateAddress(address string) (string, error) {
	a, err := mail.ParseAddress(address)
	if err != nil {
		return "", fmt.Errorf("invalid email address: %w", err)
	}
	return a.String(), nil
}

// smtpClient connects to the configured SMTP server. SMTPTLSMode "tls" uses an
// implicit TLS connection (e.g. port 465), "starttls" (default) upgrades via
// STARTTLS. If the server does not offer STARTTLS the connection is refused:
// password reset links must never travel over plaintext SMTP.
func smtpClient() (*smtp.Client, error) {
	host := net.JoinHostPort(config.SMTPHost, fmt.Sprintf("%d", config.SMTPPort))

	if config.SMTPTLSMode == "tls" {
		conn, err := tls.Dial("tcp", host, smtpTLSConfig())
		if err != nil {
			return nil, err
		}
		return smtp.NewClient(conn, config.SMTPHost)
	}

	conn, err := net.Dial("tcp", host)
	if err != nil {
		return nil, err
	}
	c, err := smtp.NewClient(conn, config.SMTPHost)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if ok, _ := c.Extension("STARTTLS"); !ok {
		c.Quit()
		return nil, errors.New("smtp: server does not offer STARTTLS, refusing to send")
	}
	if err = c.StartTLS(smtpTLSConfig()); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// mimeEncodeHeader encodes a header value as RFC 2047 encoded-word when it
// contains non-ASCII characters.
func mimeEncodeHeader(s string) string {
	return mime.QEncoding.Encode("utf-8", s)
}

// wrapBase64 encodes s as base64 with 76 character lines per RFC 2045.
func wrapBase64(s string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(s))
	var b strings.Builder
	for len(encoded) > 76 {
		b.WriteString(encoded[:76])
		b.WriteString("\r\n")
		encoded = encoded[76:]
	}
	b.WriteString(encoded)
	return b.String()
}

// GetMailMessageID returns a valid email message-id which is with the highest
// probability globally unique. It can fail, in that case the returned string
// is empty. The domain part is a fixed namespace: it must be a syntactically
// valid domain, not the (possibly arbitrary) configured SMTP host.
func GetMailMessageID() (string, error) {
	rnd := make([]byte, 12)
	if _, err := rand.Read(rnd); err != nil {
		return "", err
	}
	return "<" + time.Now().Format("2006.01.02.15.04.05") + "." + hex.EncodeToString(rnd) + "@discussiongo>", nil
}

// sendEmail sends a plain text email with the configured subject prefix.
// The whole exchange fails if no encrypted connection can be established.
func sendEmail(to, subject, body string) error {
	from, err := validateAddress(config.SMTPFrom)
	if err != nil {
		return fmt.Errorf("invalid SMTPFrom address: %w", err)
	}
	toAddr, err := validateAddress(to)
	if err != nil {
		return err
	}

	c, err := smtpClient()
	if err != nil {
		return err
	}
	defer c.Close()

	var auth smtp.Auth
	if credentials.SMTPUser != "" {
		auth = smtp.PlainAuth("", credentials.SMTPUser, credentials.SMTPPassword, config.SMTPHost)
		if err = c.Auth(auth); err != nil {
			return err
		}
	}

	if err = c.Mail(from); err != nil {
		return err
	}
	if err = c.Rcpt(toAddr); err != nil {
		return err
	}

	data, err := c.Data()
	if err != nil {
		return err
	}
	messageID, err := GetMailMessageID()
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n%s\r\n",
		from,
		toAddr,
		mimeEncodeHeader(config.EmailSubjectPrefix+subject),
		time.Now().Format(time.RFC1123Z),
		messageID,
		wrapBase64(body),
	)
	if _, err = data.Write([]byte(msg)); err != nil {
		return err
	}
	if err = data.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// notificationJob is one queued "notify watchers" task.
type notificationJob struct {
	topicID   string
	topicName string
	postID    string
	poster    string
	content   string
}

const (
	notificationQueueSize = 256
	notificationWorkers   = 4
)

var (
	notificationQueue = make(chan notificationJob, notificationQueueSize)
	workersOnce       sync.Once
)

// notifyWatchersOfNewPost queues email notifications about a new post for all
// users who explicitly watch the topic, have notifications enabled and an email
// address set, and have not been emailed within the rate limit. Emails are
// sent by a small fixed set of workers; if the queue is full the notification
// is dropped so posting never blocks or spawns unbounded goroutines.
func notifyWatchersOfNewPost(topicID, topicName, postID, poster, content string) {
	if !emailConfigured() {
		return
	}

	workersOnce.Do(func() {
		for i := 0; i < notificationWorkers; i++ {
			go notificationWorker()
		}
	})

	select {
	case notificationQueue <- notificationJob{topicID: topicID, topicName: topicName, postID: postID, poster: poster, content: content}:
	default:
		log.Println("email notification: queue full, dropping notification for topic", topicID)
	}
}

func notificationWorker() {
	for job := range notificationQueue {
		sendNotifications(job)
	}
}

func sendNotifications(job notificationJob) {
	t := GetDefaultTranslation()
	users, err := database.GetAllUser()
	if err != nil {
		log.Println("email notification: can not get users:", err)
		return
	}

	link := fmt.Sprintf("%s%s/topic.html?id=%s#post%s", config.ServerPrefix, config.ServerPath, job.topicID, job.postID)
	subject := fmt.Sprintf(t.EmailNotificationSubject, job.topicName)
	excerpt := job.content
	if len(excerpt) > 200 {
		excerpt = excerpt[:200] + "..."
	}
	body := fmt.Sprintf(t.EmailNotificationBody, job.poster, job.topicName, excerpt, link)

	rateLimit := time.Duration(config.EmailRateLimitMinutes) * time.Minute
	now := time.Now()

	for i := range users {
		u := users[i]
		if u.Name == job.poster || !u.EmailNotifications || u.Email == "" {
			continue
		}
		watched, err := database.IsExplicitlyWatched(u.Name, job.topicID)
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

		err = sendEmail(u.Email, subject, body)
		if err != nil {
			log.Println("email notification: can not send mail:", err)
			continue
		}
		// Only a successful send consumes the user's rate limit window.
		if err = database.SetLastEmail(u.Name, time.Now()); err != nil {
			log.Println("email notification: can not set last email time:", err)
		}
	}
}

// sendPasswordResetMail sends the password reset link to the user's email address.
func sendPasswordResetMail(email, user, token string) error {
	t := GetDefaultTranslation()
	link := fmt.Sprintf("%s%s/resetPassword.html?token=%s", config.ServerPrefix, config.ServerPath, token)
	subject := t.PasswordResetSubject
	body := fmt.Sprintf(t.PasswordResetBody, user, link)
	return sendEmail(email, subject, body)
}
