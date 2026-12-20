-- +goose Up
CREATE TABLE groups (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    title    TEXT    NOT NULL DEFAULT '',
    chat_id  INTEGER NOT NULL DEFAULT 0,
    topic_id INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE students (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    group_id         INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    telegram_id      INTEGER NOT NULL,
    full_name        TEXT    NOT NULL,
    role             TEXT    NOT NULL DEFAULT 'student'
                             CHECK (role IN ('admin', 'deputy', 'student')),
    is_trusted       BOOLEAN NOT NULL DEFAULT 0,
    is_ill           BOOLEAN NOT NULL DEFAULT 0,
    remind_enabled   BOOLEAN NOT NULL DEFAULT 1,
    last_morning_msg INTEGER NOT NULL DEFAULT 0,
    UNIQUE (group_id, telegram_id)
);
CREATE INDEX students_group_idx ON students (group_id, full_name COLLATE NOCASE);

CREATE TABLE invites (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    code       TEXT    NOT NULL UNIQUE,
    group_id   INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    role       TEXT    NOT NULL DEFAULT 'student'
                       CHECK (role IN ('admin', 'student')),
    max_uses   INTEGER NOT NULL DEFAULT 1,
    used_count INTEGER NOT NULL DEFAULT 0,
    expires_at INTEGER NOT NULL DEFAULT 0,
    is_revoked BOOLEAN NOT NULL DEFAULT 0
);
CREATE INDEX invites_group_idx ON invites (group_id, is_revoked);

CREATE TABLE queues (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    group_id    INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    title       TEXT    NOT NULL,
    lesson_date TEXT    NOT NULL,
    pair_number INTEGER NOT NULL DEFAULT 1,
    chat_id     INTEGER NOT NULL,
    topic_id    INTEGER NOT NULL DEFAULT 0,
    message_id  INTEGER NOT NULL DEFAULT 0,
    is_open     BOOLEAN NOT NULL DEFAULT 1,
    open_at     TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX queues_group_date_idx ON queues (group_id, lesson_date);
CREATE INDEX queues_ready_idx      ON queues (is_open, open_at) WHERE is_open = 0 AND open_at != '';

CREATE TABLE queue_entries (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    queue_id   INTEGER NOT NULL REFERENCES queues(id)   ON DELETE CASCADE,
    student_id INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    sort_key   INTEGER NOT NULL,
    UNIQUE (queue_id, student_id)
);
CREATE INDEX queue_entries_queue_sort_idx ON queue_entries (queue_id, sort_key);

CREATE TABLE attendance (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    student_id     INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    lesson_date    TEXT    NOT NULL,
    status         TEXT    NOT NULL CHECK (status IN ('present', 'partial', 'absent', 'ill')),
    attended_pairs TEXT    NOT NULL DEFAULT '',
    marked_by      TEXT    NOT NULL DEFAULT 'self'
                           CHECK (marked_by IN ('self', 'admin', 'auto', 'pulse')),
    updated_at     INTEGER NOT NULL DEFAULT (unixepoch()),
    UNIQUE (student_id, lesson_date)
);
CREATE INDEX attendance_date_idx ON attendance (lesson_date);

CREATE TABLE settings (
    group_id INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    key      TEXT    NOT NULL,
    value    TEXT    NOT NULL,
    PRIMARY KEY (group_id, key)
);

-- +goose Down
DROP TABLE settings;
DROP TABLE attendance;
DROP TABLE queue_entries;
DROP TABLE queues;
DROP TABLE invites;
DROP TABLE students;
DROP TABLE groups;