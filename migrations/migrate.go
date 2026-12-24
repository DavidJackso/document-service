package migrations

import (
	"database/sql"
	"embed"
	"io/fs"
)

//go:embed *.sql
var files embed.FS

func Apply(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("CREATE TABLE IF NOT EXISTS migrations(name TEXT PRIMARY KEY)"); err != nil {
		return err
	}
	paths, err := fs.Glob(files, "*.sql")
	if err != nil {
		return err
	}
	for _, path := range paths {
		res, err := tx.Exec("INSERT OR IGNORE INTO migrations VALUES(?)", path)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		script, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(string(script)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
