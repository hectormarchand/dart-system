package sqlite

import (
	"database/sql"
	"os"

	_ "modernc.org/sqlite"
)

// Games are stored as one JSON document per row, the shape the API already
// serves; only "active" is a column because it is the one field we query on.
const schema = `CREATE TABLE IF NOT EXISTS games (
	id     INTEGER PRIMARY KEY,
	active INTEGER NOT NULL,
	data   TEXT NOT NULL
)`

// Open opens the database file named by the "databasePath" env var (falls back
// to dart.db in the working directory) and creates the schema if needed.
func Open() (*sql.DB, error) {
	path := os.Getenv("databasePath")
	if path == "" {
		path = "dart.db"
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// SQLite allows a single writer; one connection avoids "database is locked".
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
