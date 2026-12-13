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
	"database/sql"
	"errors"
	"fmt"
)

// SetAvatar stores the avatar image of a user, replacing a possibly existing one.
func SetAvatar(user string, data []byte, contentType string) error {
	r, err := db.Exec("UPDATE avatar SET data=?, contenttype=? WHERE name=?", data, contentType, user)
	if err != nil {
		return errors.New(fmt.Sprintln("Database error:", err))
	}

	count, err := r.RowsAffected()
	if err != nil {
		return errors.New(fmt.Sprintln("Database count error:", err))
	}

	if count == 0 {
		_, err = db.Exec("INSERT INTO avatar (name, data, contenttype) VALUES (?, ?, ?)", user, data, contentType)
		if err != nil {
			return errors.New(fmt.Sprintln("Database error:", err))
		}
	}
	return nil
}

// GetAvatar returns the avatar image of a user. If the user has no avatar, data is nil.
func GetAvatar(user string) ([]byte, string, error) {
	row := db.QueryRow("SELECT data, contenttype FROM avatar WHERE name=?", user)
	var data []byte
	var contentType string
	err := row.Scan(&data, &contentType)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", nil
		}
		return nil, "", err
	}
	return data, contentType, nil
}

// HasAvatar reports whether a user has an avatar image stored.
func HasAvatar(user string) (bool, error) {
	row := db.QueryRow("SELECT COUNT(*) FROM avatar WHERE name=?", user)
	var count int
	err := row.Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// DeleteAvatar removes the avatar image of a user.
func DeleteAvatar(user string) error {
	_, err := db.Exec("DELETE FROM avatar WHERE name=?", user)
	if err != nil {
		return errors.New(fmt.Sprintln("Database error:", err))
	}
	return nil
}
