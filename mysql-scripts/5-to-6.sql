-- 5-to-6.sql: switch database and tables to utf8mb4 and repair text that was
-- stored as UTF-8 bytes in latin1 columns (shown as mojibake like "ÃŸ").
-- The two-step MODIFY via a binary type reinterprets the stored bytes as
-- UTF-8 without a lossy latin1 conversion. BLOB columns are not affected.
ALTER DATABASE discussiongo CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.user MODIFY name VARBINARY(600) NOT NULL, MODIFY salt VARBINARY(600), MODIFY encodedpasswort VARBINARY(600), MODIFY comment LONGBINARY, MODIFY invitedby VARBINARY(600), MODIFY email VARBINARY(600);
ALTER TABLE discussiongo.user MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY salt VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY encodedpasswort VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY comment LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY invitedby VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY email VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.topic MODIFY name VARBINARY(65535), MODIFY creator VARBINARY(600);
ALTER TABLE discussiongo.topic MODIFY name TEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY creator VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.post MODIFY content LONGBINARY, MODIFY poster VARBINARY(600);
ALTER TABLE discussiongo.post MODIFY content LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY poster VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.invitations MODIFY id VARBINARY(600) NOT NULL, MODIFY creator VARBINARY(600);
ALTER TABLE discussiongo.invitations MODIFY id VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY creator VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.times MODIFY name VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.times MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.events MODIFY user VARBINARY(600) NOT NULL, MODIFY topic VARBINARY(600), MODIFY affecteduser VARBINARY(600);
ALTER TABLE discussiongo.events MODIFY user VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY topic VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY affecteduser VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.files MODIFY name VARBINARY(600) NOT NULL, MODIFY user VARBINARY(600) NOT NULL, MODIFY topic VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.files MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY user VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY topic VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.authtoken MODIFY id VARBINARY(600) NOT NULL, MODIFY user VARBINARY(65535) NOT NULL;
ALTER TABLE discussiongo.authtoken MODIFY id VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY user TEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.watch MODIFY name VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.watch MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.reaction MODIFY name VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.reaction MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.avatar MODIFY name VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.avatar MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.passwordreset MODIFY name VARBINARY(600) NOT NULL, MODIFY token VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.passwordreset MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY token VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.meta MODIFY mkey VARBINARY(600) NOT NULL, MODIFY value VARBINARY(600);
ALTER TABLE discussiongo.meta MODIFY mkey VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY value VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

UPDATE discussiongo.meta SET value='MySQL-6' WHERE mkey='version';
