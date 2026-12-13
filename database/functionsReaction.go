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
	"errors"
	"fmt"
	"strconv"
)

// ToggleReaction toggles the +1 reaction of a user on a post and returns the new state.
func ToggleReaction(postID, user string) (bool, error) {
	defer SetLastUpdateTopicPost()
	postIntID, err := strconv.ParseInt(postID, 10, 64)
	if err != nil {
		return false, errors.New(fmt.Sprintln("Can not convert ID:", err))
	}

	row := db.QueryRow("SELECT COUNT(*) FROM reaction WHERE post=? AND name=?", postIntID, user)
	var count int
	err = row.Scan(&count)
	if err != nil {
		return false, err
	}

	if count > 0 {
		_, err = db.Exec("DELETE FROM reaction WHERE post=? AND name=?", postIntID, user)
		if err != nil {
			return false, errors.New(fmt.Sprintln("Database error:", err))
		}
		return false, nil
	}

	_, err = db.Exec("INSERT INTO reaction (post, name) VALUES (?, ?)", postIntID, user)
	if err != nil {
		return false, errors.New(fmt.Sprintln("Database error:", err))
	}
	return true, nil
}

// GetReactions returns the total number of reactions on a post and whether the given user reacted.
func GetReactions(postID, user string) (int, bool, error) {
	postIntID, err := strconv.ParseInt(postID, 10, 64)
	if err != nil {
		return 0, false, errors.New(fmt.Sprintln("Can not convert ID:", err))
	}

	row := db.QueryRow("SELECT COUNT(*) FROM reaction WHERE post=?", postIntID)
	var count int
	err = row.Scan(&count)
	if err != nil {
		return 0, false, err
	}

	reacted := false
	if user != "" {
		row = db.QueryRow("SELECT COUNT(*) FROM reaction WHERE post=? AND name=?", postIntID, user)
		var c int
		err = row.Scan(&c)
		if err != nil {
			return 0, false, err
		}
		reacted = c > 0
	}
	return count, reacted, nil
}

// UserReaction represents a reaction a user gave to a post, with topic context.
type UserReaction struct {
	PostID    string
	TopicID   string
	TopicName string
}

// GetReactionsOfUser returns all reactions the given user gave, with topic context.
func GetReactionsOfUser(user string) ([]UserReaction, error) {
	rows, err := db.Query("SELECT reaction.post, post.topic, topic.name FROM reaction JOIN post ON reaction.post=post.id JOIN topic ON post.topic=topic.id WHERE reaction.name=?", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	reactions := make([]UserReaction, 0)
	for rows.Next() {
		var postInt, topicInt int64
		var r UserReaction
		err = rows.Scan(&postInt, &topicInt, &r.TopicName)
		if err != nil {
			return nil, err
		}
		r.PostID = strconv.FormatInt(postInt, 10)
		r.TopicID = strconv.FormatInt(topicInt, 10)
		reactions = append(reactions, r)
	}
	return reactions, nil
}
