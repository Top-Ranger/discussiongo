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
	"strconv"
)

// SetWatched sets the watch state of a topic for a user.
func SetWatched(user, topicID string, watched bool) error {
	topicIntID, err := strconv.ParseInt(topicID, 10, 64)
	if err != nil {
		return errors.New(fmt.Sprintln("Can not convert ID:", err))
	}

	r, err := db.Exec("UPDATE watch SET watched=? WHERE name=? AND topic=?", watched, user, topicIntID)
	if err != nil {
		return errors.New(fmt.Sprintln("Database error:", err))
	}

	count, err := r.RowsAffected()
	if err != nil {
		return errors.New(fmt.Sprintln("Database count error:", err))
	}

	if count == 0 {
		_, err = db.Exec("INSERT INTO watch (name, topic, watched) VALUES (?, ?, ?)", user, topicIntID, watched)
		if err != nil {
			return errors.New(fmt.Sprintln("Database error:", err))
		}
	}
	return nil
}

// GetWatchedStates returns the watch state of the given topics for a user.
// Topics without a database entry are watched by default.
func GetWatchedStates(user string, topicIDs []string) ([]bool, error) {
	states := make([]bool, len(topicIDs))
	for i := range states {
		states[i] = true
	}

	if len(topicIDs) == 0 {
		return states, nil
	}

	rows, err := db.Query("SELECT topic, watched FROM watch WHERE name=?", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	watched := make(map[int64]bool)
	for rows.Next() {
		var topicInt int64
		var w bool
		err = rows.Scan(&topicInt, &w)
		if err != nil {
			return nil, err
		}
		watched[topicInt] = w
	}

	for i := range topicIDs {
		id, err := strconv.ParseInt(topicIDs[i], 10, 64)
		if err != nil {
			return nil, errors.New(fmt.Sprintln("Can not convert ID:", err))
		}
		if w, ok := watched[id]; ok {
			states[i] = w
		}
	}
	return states, nil
}

// WatchState represents the watch state of a single topic for a user.
type WatchState struct {
	TopicID string
	Watched bool
}

// GetWatchStatesOfUser returns all stored watch states of a user.
func GetWatchStatesOfUser(user string) ([]WatchState, error) {
	rows, err := db.Query("SELECT topic, watched FROM watch WHERE name=?", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	states := make([]WatchState, 0)
	for rows.Next() {
		var topicInt int64
		var w bool
		err = rows.Scan(&topicInt, &w)
		if err != nil {
			return nil, err
		}
		states = append(states, WatchState{TopicID: strconv.FormatInt(topicInt, 10), Watched: w})
	}
	return states, nil
}

// IsExplicitlyWatched reports whether the user has an explicit watch row with watched=true for the topic.
// Topics without a row are implicitly watched for the "new" marker, but not for email notifications.
func IsExplicitlyWatched(user, topicID string) (bool, error) {
	topicIntID, err := strconv.ParseInt(topicID, 10, 64)
	if err != nil {
		return false, errors.New(fmt.Sprintln("Can not convert ID:", err))
	}

	row := db.QueryRow("SELECT watched FROM watch WHERE name=? AND topic=?", user, topicIntID)
	var watched bool
	err = row.Scan(&watched)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return watched, nil
}
