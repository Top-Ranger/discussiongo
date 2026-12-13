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

package database

import (
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"errors"
	"fmt"
	"time"
)

// passwordResetTokenDuration is how long a password reset token stays valid.
const passwordResetTokenDuration = time.Hour

// CreatePasswordResetToken creates a single-use password reset token for a user and returns it.
func CreatePasswordResetToken(user string) (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	token := base32.StdEncoding.EncodeToString(b)
	expires := time.Now().Add(passwordResetTokenDuration).Unix()

	r, err := db.Exec("UPDATE passwordreset SET token=?, expires=? WHERE name=?", token, expires, user)
	if err != nil {
		return "", errors.New(fmt.Sprintln("Database error:", err))
	}
	count, err := r.RowsAffected()
	if err != nil {
		return "", errors.New(fmt.Sprintln("Database count error:", err))
	}
	if count == 0 {
		_, err = db.Exec("INSERT INTO passwordreset (name, token, expires) VALUES (?, ?, ?)", user, token, expires)
		if err != nil {
			return "", errors.New(fmt.Sprintln("Database error:", err))
		}
	}
	return token, nil
}

// GetPasswordResetUser returns the user name for a valid (existing, unexpired) reset token.
func GetPasswordResetUser(token string) (string, error) {
	row := db.QueryRow("SELECT name, expires FROM passwordreset WHERE token=?", token)
	var name string
	var expires int64
	err := row.Scan(&name, &expires)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", errors.New("invalid token")
		}
		return "", err
	}
	if time.Now().Unix() > expires {
		return "", errors.New("token expired")
	}
	return name, nil
}

// DeletePasswordResetToken removes a reset token (single use).
func DeletePasswordResetToken(token string) error {
	_, err := db.Exec("DELETE FROM passwordreset WHERE token=?", token)
	if err != nil {
		return errors.New(fmt.Sprintln("Database error:", err))
	}
	return nil
}

// DeletePasswordResetOfUser removes all reset tokens of a user (e.g. on account deletion).
func DeletePasswordResetOfUser(user string) error {
	_, err := db.Exec("DELETE FROM passwordreset WHERE name=?", user)
	if err != nil {
		return errors.New(fmt.Sprintln("Database error:", err))
	}
	return nil
}
