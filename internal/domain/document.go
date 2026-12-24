package domain

import "errors"

var (
	ErrInvalid      = errors.New("invalid parameters")
	ErrUnauthorized = errors.New("invalid credentials or session")
	ErrForbidden    = errors.New("access denied")
)

type Document struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Mime    string   `json:"mime"`
	File    bool     `json:"file"`
	Public  bool     `json:"public"`
	Created string   `json:"created"`
	Grant   []string `json:"grant"`
}

type Upload struct {
	Document
	Body, JSON []byte
}

type Content struct {
	Owner, Mime string
	File        bool
	Body        []byte
}

type Filter struct {
	Owner, Key, Value, Limit string
}
