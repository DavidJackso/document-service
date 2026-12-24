package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"

	"github.com/DavidJackso/document-service/internal/domain"
	"github.com/DavidJackso/document-service/migrations"
	_ "github.com/mattn/go-sqlite3"
)

type SQLite struct{ db *sql.DB }

func Open(path string) (*SQLite, error) {
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=on")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	if err = migrations.Apply(db); err != nil {
		db.Close()
		return nil, err
	}
	return &SQLite{db}, nil
}

func (s *SQLite) Close() error { return s.db.Close() }

func (s *SQLite) CreateUser(ctx context.Context, login string, hash []byte) error {
	res, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO users VALUES(?,?)", login, hash)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrInvalid
	}
	return nil
}

func (s *SQLite) PasswordHash(ctx context.Context, login string) ([]byte, error) {
	var hash []byte
	err := s.db.QueryRowContext(ctx, "SELECT hash FROM users WHERE login=?", login).Scan(&hash)
	if err == sql.ErrNoRows {
		return nil, domain.ErrUnauthorized
	}
	return hash, err
}

func (s *SQLite) Save(ctx context.Context, owner string, u domain.Upload) error {
	grants, err := json.Marshal(u.Grant)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO docs(id,owner,name,mime,file,public,created,grants,body,extra)
 VALUES(?,?,?,?,?,?,datetime('now'),?,?,?)`, u.ID, owner, u.Name, u.Mime, u.File, u.Public, string(grants), u.Body, string(u.JSON))
	return err
}

func (s *SQLite) Delete(ctx context.Context, owner, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM docs WHERE id=? AND owner=?", id, owner)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrForbidden
	}
	return nil
}

const visible = `(owner=? OR public OR EXISTS(SELECT 1 FROM json_each(grants) WHERE value=?))`

func (s *SQLite) Get(ctx context.Context, user, id string) (domain.Content, error) {
	var c domain.Content
	err := s.db.QueryRowContext(ctx, "SELECT owner,mime,file,body FROM docs WHERE id=? AND "+visible, id, user, user).Scan(&c.Owner, &c.Mime, &c.File, &c.Body)
	if err == sql.ErrNoRows {
		var exists bool
		if err = s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM docs WHERE id=?)", id).Scan(&exists); err != nil {
			return c, err
		}
		if exists {
			return c, domain.ErrForbidden
		}
		return c, domain.ErrInvalid
	}
	return c, err
}

func (s *SQLite) List(ctx context.Context, login string, f domain.Filter) ([]domain.Document, error) {
	owner, key, value, limit := f.Owner, f.Key, f.Value, f.Limit
	query := "SELECT id,name,mime,file,public,created,grants FROM docs WHERE owner=? AND " + visible
	args := []any{owner, login, login}
	switch key {
	case "":
		if value != "" {
			return nil, domain.ErrInvalid
		}
	case "name", "mime", "id", "created":
		query += " AND " + key + "=?"
		args = append(args, value)
	case "public", "file":
		b, err := strconv.ParseBool(value)
		if err != nil {
			return nil, domain.ErrInvalid
		}
		query += " AND " + key + "=?"
		args = append(args, b)
	case "grant":
		query += " AND EXISTS(SELECT 1 FROM json_each(grants) WHERE value=?)"
		args = append(args, value)
	default:
		return nil, domain.ErrInvalid
	}
	query += " ORDER BY name,created,id"
	if limit != "" {
		n, err := strconv.Atoi(limit)
		if err != nil || n < 1 {
			return nil, domain.ErrInvalid
		}
		query += " LIMIT ?"
		args = append(args, n)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	docs := []domain.Document{}
	for rows.Next() {
		var d domain.Document
		var grants string
		if err = rows.Scan(&d.ID, &d.Name, &d.Mime, &d.File, &d.Public, &d.Created, &grants); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(grants), &d.Grant); err != nil {
			return nil, err
		}
		docs = append(docs, d)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return docs, nil
}
