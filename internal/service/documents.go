package service

import (
	"context"
	"encoding/json"
	"github.com/DavidJackso/document-service/internal/domain"
	"mime"
	"strings"
)

type Store interface {
	Save(context.Context, string, domain.Upload) error
	Delete(context.Context, string, string) error
	Get(context.Context, string, string) (domain.Content, error)
	List(context.Context, string, domain.Filter) ([]domain.Document, error)
}

type Documents struct{ store Store }

func NewDocuments(store Store) *Documents { return &Documents{store: store} }

func (d *Documents) Upload(ctx context.Context, owner string, u domain.Upload) error {
	if strings.TrimSpace(u.Name) == "" || len(u.JSON) > 0 && !json.Valid(u.JSON) {
		return domain.ErrInvalid
	}
	if u.Grant == nil {
		u.Grant = []string{}
	}
	for _, login := range u.Grant {
		if !loginRE.MatchString(login) {
			return domain.ErrInvalid
		}
	}
	if u.File {
		if _, _, err := mime.ParseMediaType(u.Mime); err != nil || strings.ContainsAny(u.Mime, "\r\n") {
			return domain.ErrInvalid
		}
	} else {
		if len(u.JSON) == 0 {
			return domain.ErrInvalid
		}
		u.Body, u.JSON, u.Mime = u.JSON, nil, "application/json"
	}
	u.ID = randomID()
	return d.store.Save(ctx, owner, u)
}

func (d *Documents) List(ctx context.Context, user string, f domain.Filter) ([]domain.Document, error) {
	if f.Owner == "" {
		f.Owner = user
	}
	return d.store.List(ctx, user, f)
}

func (d *Documents) Get(ctx context.Context, user, id string) (domain.Content, error) {
	return d.store.Get(ctx, user, id)
}

func (d *Documents) Delete(ctx context.Context, user, id string) error {
	return d.store.Delete(ctx, user, id)
}
