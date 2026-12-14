// SPDX-License-Identifier: Apache-2.0
// Copyright 2020,2021 Marcus Soll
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
	"strings"
	"time"
)

// GetPosts returns all posts of a topic from the database.
func GetPosts(topicID string) ([]Post, error) {
	topicIntID, err := strconv.ParseInt(topicID, 10, 64)
	if err != nil {
		return nil, errors.New(fmt.Sprintln("Can not convert ID:", err))
	}

	rows, err := db.Query("SELECT * FROM post WHERE topic=? ORDER BY time ASC", topicIntID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	posts := make([]Post, 0)

	for rows.Next() {
		p := Post{}
		var timeInt int64
		var topicInt int64
		var intID int64
		var editedInt int64
		err = rows.Scan(&intID, &p.Content, &p.Poster, &timeInt, &topicInt, &p.Edited, &editedInt)
		if err != nil {
			return nil, err
		}
		p.ID = strconv.FormatInt(intID, 10)
		p.TopicID = strconv.FormatInt(topicInt, 10)
		p.Time = time.Unix(timeInt, 0)
		p.EditedTime = time.Unix(editedInt, 0)
		posts = append(posts, p)
	}
	return posts, nil
}

// GetSinglePost returns the post associated with the given ID.
func GetSinglePost(ID string) (Post, error) {
	intID, err := strconv.ParseInt(ID, 10, 64)
	if err != nil {
		return Post{}, errors.New(fmt.Sprintln("Can not convert ID:", err))
	}

	rows, err := db.Query("SELECT * FROM post WHERE id=?", intID)
	if err != nil {
		return Post{}, err
	}
	defer rows.Close()

	if rows.Next() {
		p := Post{}
		var timeInt int64
		var topicInt int64
		var intID int64
		var editedInt int64
		err = rows.Scan(&intID, &p.Content, &p.Poster, &timeInt, &topicInt, &p.Edited, &editedInt)
		if err != nil {
			return Post{}, err
		}
		p.ID = strconv.FormatInt(intID, 10)
		p.TopicID = strconv.FormatInt(topicInt, 10)
		p.Time = time.Unix(timeInt, 0)
		p.EditedTime = time.Unix(editedInt, 0)
		return p, nil
	}
	return Post{}, errors.New("No such post")
}

// GetPostsByUser returns all posts of a user from the database.
func GetPostsByUser(user string) ([]Post, error) {
	exists, err := UserExists(user)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, errors.New("User does not exist")
	}

	rows, err := db.Query("SELECT * FROM post WHERE poster=? ORDER BY time DESC", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	posts := make([]Post, 0)

	for rows.Next() {
		p := Post{}
		var timeInt int64
		var topicInt int64
		var intID int64
		var editedInt int64
		err = rows.Scan(&intID, &p.Content, &p.Poster, &timeInt, &topicInt, &p.Edited, &editedInt)
		if err != nil {
			return nil, err
		}
		p.ID = strconv.FormatInt(intID, 10)
		p.TopicID = strconv.FormatInt(topicInt, 10)
		p.Time = time.Unix(timeInt, 0)
		p.EditedTime = time.Unix(editedInt, 0)
		posts = append(posts, p)
	}
	return posts, nil
}

// AddPost saves a post to the database.
func AddPost(topicID, user, content string) (string, error) {
	defer SetLastUpdateTopicPost()
	topicIntID, err := strconv.ParseInt(topicID, 10, 64)
	if err != nil {
		return "", errors.New(fmt.Sprintln("Can not convert ID:", err))
	}

	date := time.Now().Unix()
	r, err := db.Exec("INSERT INTO post (content, poster, time, topic) VALUES (?, ?, ?, ?)", content, user, date, topicIntID)
	if err != nil {
		return "", errors.New(fmt.Sprintln("Database error:", err))
	}

	id, err := r.LastInsertId()
	if err != nil {
		return "", errors.New(fmt.Sprintln("Database id error:", err))
	}

	return strconv.FormatInt(id, 10), nil
}

// DeletePost removes a post completely from the database. This action can not be undone.
func DeletePost(topicID, ID string) error {
	defer SetLastUpdateTopicPost()
	topicIntID, err := strconv.ParseInt(topicID, 10, 64)
	if err != nil {
		return errors.New(fmt.Sprintln("Can not convert ID:", err))
	}
	postIntID, err := strconv.ParseInt(ID, 10, 64)
	if err != nil {
		return errors.New(fmt.Sprintln("Can not convert ID:", err))
	}

	r, err := db.Exec("DELETE FROM post WHERE id=? AND topic=?", postIntID, topicIntID)
	if err != nil {
		return errors.New(fmt.Sprintln("Database error:", err))
	}

	count, err := r.RowsAffected()
	if err != nil {
		return errors.New(fmt.Sprintln("Database count error:", err))
	}

	if count != 1 {
		return errors.New(fmt.Sprintln("Delete count is", count))
	}
	return nil
}

// EditPost replaces the content of a post and marks it as edited.
func EditPost(topicID, ID, content string) error {
	defer SetLastUpdateTopicPost()
	topicIntID, err := strconv.ParseInt(topicID, 10, 64)
	if err != nil {
		return errors.New(fmt.Sprintln("Can not convert ID:", err))
	}
	postIntID, err := strconv.ParseInt(ID, 10, 64)
	if err != nil {
		return errors.New(fmt.Sprintln("Can not convert ID:", err))
	}

	r, err := db.Exec("UPDATE post SET content=?, edited=1, editedtime=? WHERE id=? AND topic=?", content, time.Now().Unix(), postIntID, topicIntID)
	if err != nil {
		return errors.New(fmt.Sprintln("Database error:", err))
	}

	count, err := r.RowsAffected()
	if err != nil {
		return errors.New(fmt.Sprintln("Database count error:", err))
	}

	if count != 1 {
		return errors.New(fmt.Sprintln("Update count is", count))
	}
	return nil
}

// CountPostsSince returns the number of posts in a topic created after the given time.
func CountPostsSince(topicID string, since time.Time) (int, error) {
	topicIntID, err := strconv.ParseInt(topicID, 10, 64)
	if err != nil {
		return 0, errors.New(fmt.Sprintln("Can not convert ID:", err))
	}

	row := db.QueryRow("SELECT COUNT(*) FROM post WHERE topic=? AND time>?", topicIntID, since.Unix())
	var count int
	err = row.Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// escapeLike escapes the LIKE wildcards and the escape character in a search term.
// The escape character is '|' (see likePattern) because it is portable across
// MySQL, MariaDB (regardless of NO_BACKSLASH_ESCAPES) and SQLite, unlike '\'.
func escapeLike(s string) string {
	r := strings.NewReplacer(`|`, `||`, `%`, `|%`, `_`, `|_`)
	return r.Replace(s)
}

const likePattern = ` LIKE ? ESCAPE '|'`

// SearchPosts returns posts whose content matches the search term (case-insensitive substring).
func SearchPosts(query string, limit int) ([]PostWithTopic, error) {
	rows, err := db.Query("SELECT post.id, post.content, post.poster, post.time, post.topic, post.edited, post.editedtime, topic.name FROM post JOIN topic ON post.topic=topic.id WHERE post.content"+likePattern+" ORDER BY post.time DESC LIMIT ?", "%"+escapeLike(query)+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	posts := make([]PostWithTopic, 0)
	for rows.Next() {
		p := PostWithTopic{}
		var timeInt int64
		var topicInt int64
		var intID int64
		var editedInt int64
		err = rows.Scan(&intID, &p.Content, &p.Poster, &timeInt, &topicInt, &p.Edited, &editedInt, &p.TopicName)
		if err != nil {
			return nil, err
		}
		p.ID = strconv.FormatInt(intID, 10)
		p.TopicID = strconv.FormatInt(topicInt, 10)
		p.Time = time.Unix(timeInt, 0)
		p.EditedTime = time.Unix(editedInt, 0)
		posts = append(posts, p)
	}
	return posts, nil
}

// GetLatestPosts returns the newest posts across all topics together with their topic names.
func GetLatestPosts(limit int) ([]PostWithTopic, error) {
	rows, err := db.Query("SELECT post.id, post.content, post.poster, post.time, post.topic, post.edited, post.editedtime, topic.name FROM post JOIN topic ON post.topic=topic.id ORDER BY post.time DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	posts := make([]PostWithTopic, 0)
	for rows.Next() {
		p := PostWithTopic{}
		var timeInt int64
		var topicInt int64
		var intID int64
		var editedInt int64
		err = rows.Scan(&intID, &p.Content, &p.Poster, &timeInt, &topicInt, &p.Edited, &editedInt, &p.TopicName)
		if err != nil {
			return nil, err
		}
		p.ID = strconv.FormatInt(intID, 10)
		p.TopicID = strconv.FormatInt(topicInt, 10)
		p.Time = time.Unix(timeInt, 0)
		p.EditedTime = time.Unix(editedInt, 0)
		posts = append(posts, p)
	}
	return posts, nil
}
