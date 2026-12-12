package storage

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

const driverName = "sqlite"

type DB struct {
	Writer *sql.DB
	Reader *sql.DB
}

func Open(path string) (*DB, error) {
	writer, err := openOne(path)
	if err != nil {
		return nil, err
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)

	reader, err := openOne(path)
	if err != nil {
		_ = writer.Close()
		return nil, err
	}
	reader.SetMaxOpenConns(4)
	reader.SetMaxIdleConns(4)

	db := &DB{Writer: writer, Reader: reader}
	if err := Migrate(writer); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func openOne(path string) (*sql.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)", path)
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, err
	}
	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("%s: %w", p, err)
		}
	}
	db.SetConnMaxLifetime(0)
	return db, nil
}

func (db *DB) Close() error {
	var err1, err2 error
	if db.Writer != nil {
		err1 = db.Writer.Close()
	}
	if db.Reader != nil {
		err2 = db.Reader.Close()
	}
	if err1 != nil {
		return err1
	}
	return err2
}

func NowUTC() time.Time {
	return time.Now().UTC()
}
