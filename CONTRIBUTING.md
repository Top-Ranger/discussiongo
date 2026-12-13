# Contributing to DiscussionGo!

Design philosophy (applies to every change): **simple, self-contained, easy to deploy, simplicity over features**. Header/footer without logo, grey body design. Do not add dependencies unless the repo already uses them or the feature is impossible without one.

This document is a checklist of the things that are easy to forget when adding a feature. **Follow it for every change**, whether written by a human or an AI.

## 1. Translations (always, for every user-visible string)

- Add the field to the `Translation` struct in `translation.go` **and** the key to **both** `translation/en.json` and `translation/de.json`.
- Verify parity (struct fields == JSON keys in both files):
  ```sh
  python3 - <<'EOF'
  import json, re
  src = open('translation.go').read()
  m = re.search(r'type Translation struct \{(.*?)\n\}', src, re.S)
  fields = [l.split()[0] for l in m.group(1).strip().split('\n') if l.strip()]
  for lang in ('en', 'de'):
      d = json.load(open(f'translation/{lang}.json'))
      print(lang, 'missing:', [f for f in fields if f not in d], 'extra:', [k for k in d if k not in fields])
  EOF
  ```
- Never reuse an existing key with a different meaning; if a key already exists (e.g. `ResetPassword`, `ResetPasswordTitle`), use it instead of adding a duplicate.

## 2. Database schema changes

If you add a table or column:

- **SQLite** (`database/internal_sqlite.go`): bump the version in the `INSERT INTO meta VALUES ('version', N)` for new files, add the table/column to the fresh-install schema, and add a `case N-1:` migration block that ends with `fallthrough` into `default`. Column order matters: `SELECT *` scans rely on it, so append new columns at the end and update **every** `rows.Scan(...)` for that table (grep for `SELECT * FROM <table>`).
- **MySQL** (`database/internal_mysql.go` + `mysql-scripts/`): bump `databaseVersion`, update `mysql-scripts/create.sql` to create the latest schema, and add a migration script `mysql-scripts/<old>-to-<new>.sql`. Keep column types compatible with the Go scan targets (`BOOL`→bool, `BIGINT UNSIGNED`→int64, `VARCHAR`/`TEXT`→string).
  - **Important**: all packages (`database`, `accesstimes`, `authtoken`, `events`, `files`) share the same MySQL database and therefore the same `meta` table, but each has its own `databaseVersion` constant in its `internal_mysql.go`. On a version bump, update **all five constants** to the same value — otherwise startup panics with `database is X, should be Y` (SQLite is unaffected: each package uses its own `.sqlite3` file).
- Write a throwaway migration test (old schema → `InitDB` → verify old rows readable and new tables usable), run it, then delete it.

## 3. GDPR / DSGVO export (`impressum.go`)

Every new piece of **per-user** data must be added to the `DSGVOExport` struct and populated in `dsgvoExportHandleFunc`:

- If it is a field of an already-exported struct (e.g. `database.User`, `database.Post`), it is exported automatically — check that the struct is the exported one.
- New tables with user data (watch states, reactions, avatar, …) need explicit export fields + a DB accessor.
- **Secrets are never exported**: auth tokens are blinded, password reset tokens and CSRF tokens are not exported at all — list them in `NotExported` so users see they exist.
- On account deletion (`userDeleteUserHandleFunc`), delete the user's rows from every new table too.

## 4. Credentials / secrets

- Secrets (DB DSN, SMTP user/password, …) go into the **credentials file** (`CredentialsPath` in `config.json`, default `./credentials.json`), never into `config.json`.
- If a new secret is needed, add it to `credentialsData` in `config.go` and to `credentials.json`; keep the deprecated `config.json` fields as fallback only.

## 5. Security checklist for every new route

- Mutating routes: `requireLogin(requireCSRFToken(...))`; admin-only: `requireAdmin(...)`; read routes: `requireReadAccess(...)`. Anonymous state-changing forms (login, password reset) verify a token for the `csrfLoginPrincipal` manually.
- Check ownership/permissions in the handler itself (e.g. only poster/admin may edit), never rely on hiding the button.
- Never reveal whether a user exists (password reset answers generically).
- User-uploaded content served back needs a sniffed/whitelisted `Content-Type` + `X-Content-Type-Options: nosniff`.
- SQL: use bound parameters; escape `LIKE` wildcards (`%`, `_`, escape char) in search.
- Templates: rely on html/template escaping; for JS string literals use the `js` escaper (`{{.X | js}}`).
- Password reset tokens: random (32 bytes), single-use, expiry (1 h), delete all sessions after reset.

## 6. Behaviour conventions

- Watch semantics: no `watch` row = implicitly watched for "new" markers, but **not** for email notifications (`IsExplicitlyWatched` requires an explicit `watched=1` row).
- Any content change that others should see must call `database.SetLastUpdateTopicPost()` (usually via `defer` in the DB function) so the auto-reload poll picks it up.
- Email sending (if SMTP configured) happens asynchronously and is rate-limited per user (`user.lastemail`, `EmailRateLimitMinutes`); the feature is fully disabled when `SMTPHost`/`SMTPFrom` are empty — do not break that.

## 7. Building, testing, verifying

```sh
go build ./...                 # nodb stub
go build -tags sqlite ./...
go build -tags mysql ./...
go vet -tags sqlite ./...
go test -tags sqlite ./...
```

For feature work, write a temporary in-process test (`httptest` + `chain(router, ...)`) covering the new routes and permission denials, plus a schema migration test if the schema changed. **Delete scratch tests before committing.**

## 8. Committing

- Stage only the files the change touched; never commit scratch tests, local databases, or real credentials.
