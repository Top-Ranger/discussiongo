//go:build mysql

// SPDX-License-Identifier: Apache-2.0
// Copyright 2021,2022,2024 Marcus Soll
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

package accesstimes

import (
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// databaseVersion must match the database package and mysql-scripts/create.sql:
// all packages share the same MySQL database and therefore the same meta table.
const databaseVersion = "MySQL-6"

func withUTF8mb4(config string) string {
	if strings.Contains(config, "collation=") || strings.Contains(config, "charset=") {
		return config
	}
	sep := "?"
	if strings.Contains(config, "?") {
		sep = "&"
	}
	return config + sep + "collation=utf8mb4_unicode_ci"
}

// InitDB initialises the database.
// Must be called before any other function.
// Config expects a DSN.
func InitDB(config string) error {
	newDb, err := sql.Open("mysql", withUTF8mb4(config))
	if err != nil {
		return fmt.Errorf("accesstimes: can not open '[blinded]': %w", err)
	}

	// Check version
	rows, err := newDb.Query("SELECT value FROM meta WHERE mkey=?", "version")
	if err != nil {
		return err
	}
	defer rows.Close()

	if !rows.Next() {
		return fmt.Errorf("database has no version")
	}

	var version string
	err = rows.Scan(&version)
	if err != nil {
		return err
	}

	if version != databaseVersion {
		return fmt.Errorf("database is %s, should be %s", version, databaseVersion)
	}

	// Everything ok
	db = newDb
	db.SetConnMaxLifetime(time.Minute * 1)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)

	go worker()
	return nil
}

// WaitWrite waits for an asynchronous write to finish.
// It must be used if it is required that new values from SaveTime are returned in GetTimes / GetUserTimes.
func WaitWrite() {
}

func worker() {
	for {
		select {
		case x := <-saveTime:
			_, err := db.Exec("REPLACE INTO times VALUES (?, ?, ?)", x.Name, x.Topic, x.Time.Unix())
			if err != nil {
				log.Println("Can not insert access time:", err)
			}
		case _ = <-deleteUser:
		}
	}
}
