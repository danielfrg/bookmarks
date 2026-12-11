// Package sqlite is the app's SQLite driver. It opens the database the way the framework's own
// driver does, except for the journal: the database file lives on NFS, where WAL's shared memory
// does not work, so it keeps the rollback journal.
package sqlite

import (
	"database/sql"
	"net/url"
	"path/filepath"
	"strings"

	"go.laravel.com/db"
	laravelsqlite "go.laravel.com/db/sqlite"
	"modernc.org/sqlite"
)

var Driver db.Driver = driver{}

type driver struct{}

func (driver) Schemes() []string {
	return laravelsqlite.Driver.Schemes()
}

func (driver) Open(cfg db.Config) (*sql.DB, db.Dialect, error) {
	rest := strings.TrimPrefix(cfg.URL[len("sqlite:"):], "//")
	path, query, _ := strings.Cut(rest, "?")

	memory := path == ":memory:"
	if memory {
		return laravelsqlite.Driver.Open(cfg)
	}

	params, err := url.ParseQuery(query)
	if err != nil {
		return nil, 0, err
	}
	params.Add("_pragma", "foreign_keys(1)")
	params.Add("_pragma", "busy_timeout(5000)")
	params.Add("_pragma", "journal_mode(delete)")
	params.Set("_time_format", "sqlite")
	params.Set("_timezone", "UTC")
	params.Set("_txlock", "immediate")
	params.Set("_dqs", "0")

	if !filepath.IsAbs(path) && cfg.BasePath != "" {
		path = filepath.Join(cfg.BasePath, path)
	}

	connector, err := sqlite.NewConnector(path + "?" + params.Encode())
	if err != nil {
		return nil, 0, err
	}
	pool := sql.OpenDB(cfg.WrapConnector(connector))
	cfg.Apply(pool)

	return pool, db.SQLite, nil
}

func (driver) Code(err error) string {
	return laravelsqlite.Driver.Code(err)
}

func (driver) Failure(err error) db.Failure {
	return laravelsqlite.Driver.Failure(err)
}
