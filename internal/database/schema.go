package database

// createTableSQL creates the base schema. Older databases may not have all
// tables/columns; migrateSchema handles upgrades from earlier versions.
const createTableSQL = `
CREATE TABLE IF NOT EXISTS conversions (
    file_hash                TEXT    NOT NULL,
    drive_root               TEXT    NOT NULL,
    source_path              TEXT,
    original_size            INTEGER NOT NULL,
    converted_size           INTEGER,
    output_path              TEXT,
    note                     TEXT,
    error                    TEXT,
    source_codec             TEXT,
    target_codec             TEXT,
    source_container         TEXT,
    width                    INTEGER,
    height                   INTEGER,
    duration_secs            REAL,
    converted_at             TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    conversion_duration_secs REAL,
    effective_crf            INTEGER,
    vmaf_score               REAL,
    vmaf_min                 REAL,
    quality_metric           TEXT,
    run_id                   INTEGER,
    PRIMARY KEY (file_hash, drive_root)
);
CREATE INDEX IF NOT EXISTS idx_conversions_drive ON conversions(drive_root);
CREATE INDEX IF NOT EXISTS idx_conversions_error ON conversions(error) WHERE error IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_conversions_note ON conversions(note) WHERE note IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_conversions_converted_at ON conversions(converted_at);
-- idx_conversions_run is created inside migrateSchema, *after* the run_id
-- column has been ensured on legacy databases.

CREATE TABLE IF NOT EXISTS runs (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    started_at        TIMESTAMP NOT NULL,
    ended_at          TIMESTAMP,
    source_paths      TEXT,                 -- newline-separated list of input paths
    output_drive      TEXT,                 -- "" means same-drive
    encoder           TEXT,
    quality_preset    TEXT,
    film_grain        INTEGER,
    parallel_jobs     INTEGER,
    file_count        INTEGER NOT NULL DEFAULT 0,
    original_bytes    INTEGER NOT NULL DEFAULT 0,
    converted_bytes   INTEGER NOT NULL DEFAULT 0,
    error_count       INTEGER NOT NULL DEFAULT 0,
    not_beneficial    INTEGER NOT NULL DEFAULT 0,
    note              TEXT                  -- e.g. "legacy" for synthesised runs
);
CREATE INDEX IF NOT EXISTS idx_runs_started_at ON runs(started_at);
`

// createRunFilesSQL creates the per-run history table.
const createRunFilesSQL = `
CREATE TABLE IF NOT EXISTS run_files (
    run_id          INTEGER NOT NULL,
    file_hash       TEXT    NOT NULL,
    drive_root      TEXT    NOT NULL,
    source_path     TEXT,
    output_path     TEXT,
    original_size   INTEGER NOT NULL,
    converted_size  INTEGER,
    note            TEXT,
    error           TEXT,
    source_codec    TEXT,
    target_codec    TEXT,
    effective_crf   INTEGER,
    vmaf_score      REAL,
    vmaf_min        REAL,
    quality_metric  TEXT,
    converted_at    TIMESTAMP,
    PRIMARY KEY (run_id, file_hash, drive_root)
);
CREATE INDEX IF NOT EXISTS idx_run_files_run ON run_files(run_id);
CREATE INDEX IF NOT EXISTS idx_run_files_hash ON run_files(file_hash);
`

// createConcurrencySamplesSQL stores per-run worker concurrency samples over time.
const createConcurrencySamplesSQL = `
CREATE TABLE IF NOT EXISTS run_concurrency_samples (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id         INTEGER NOT NULL,
    ts             TIMESTAMP NOT NULL,
    active_workers INTEGER NOT NULL,
    max_workers    INTEGER NOT NULL,
    activity_state TEXT NOT NULL DEFAULT 'full'
);
CREATE INDEX IF NOT EXISTS idx_run_concurrency_run_ts ON run_concurrency_samples(run_id, ts);
`

// createOwnOutputsSQL remembers the hash of each converted file that took the
// place of its original, so that no later run converts it again.
const createOwnOutputsSQL = `
CREATE TABLE IF NOT EXISTS own_outputs (
    file_hash TEXT PRIMARY KEY
);
`

// createFileHashesSQL remembers the hash of each file with the size and times it
// had, so that an unchanged file is not read again.
const createFileHashesSQL = `
CREATE TABLE IF NOT EXISTS file_hashes (
    path        TEXT    NOT NULL,
    partial     INTEGER NOT NULL,
    size        INTEGER NOT NULL,
    mod_time    INTEGER NOT NULL,
    change_time INTEGER NOT NULL,
    file_hash   TEXT    NOT NULL,
    PRIMARY KEY (path, partial)
);
`

// createDuplicatesSQL remembers the files that a run left out because another
// file has the same content, so that the copies can be removed later.
const createDuplicatesSQL = `
CREATE TABLE IF NOT EXISTS duplicates (
    path       TEXT PRIMARY KEY,
    same_as    TEXT    NOT NULL,
    file_hash  TEXT    NOT NULL,
    drive_root TEXT    NOT NULL,
    size       INTEGER NOT NULL,
    run_id     INTEGER NOT NULL,
    found_at   TEXT    NOT NULL
);
`
