package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"github.com/DavidJackso/document-service/internal/domain"
	"golang.org/x/crypto/bcrypt"
	"regexp"
	"sync"
	"unicode"
	"unicode/utf8"
)

type Users interface {
	CreateUser(context.Context, string, []byte) error
	PasswordHash(context.Context, string) ([]byte, error)
}

type Auth struct {
	users    Users
	admin    string
	sessions sync.Map
}

func NewAuth(users Users, admin string) *Auth { return &Auth{users: users, admin: admin} }

func randomID() string {
	var b [32]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

var loginRE = regexp.MustCompile("^[A-Za-z0-9]{8,}$")

func valid(p string) bool {
	var upper, lower, num, sym bool
	for _, c := range p {
		upper = upper || unicode.IsUpper(c)
		lower = lower || unicode.IsLower(c)
		num = num || unicode.IsDigit(c)
		sym = sym || (!unicode.IsLetter(c) && !unicode.IsNumber(c))
	}
	return upper && lower && num && sym && utf8.RuneCountInString(p) >= 8 && len(p) <= 72
}

func (a *Auth) Register(ctx context.Context, admin, login, password string) error {
	if a.admin == "" || subtle.ConstantTimeCompare([]byte(a.admin), []byte(admin)) != 1 {
		return domain.ErrForbidden
	}
	if !loginRE.MatchString(login) || !valid(password) {
		return domain.ErrInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return a.users.CreateUser(ctx, login, hash)
}

func (a *Auth) Login(ctx context.Context, login, password string) (string, error) {
	hash, err := a.users.PasswordHash(ctx, login)
	if err != nil {
		return "", err
	}
	if len(password) > 72 || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
		return "", domain.ErrUnauthorized
	}
	token := randomID()
	a.sessions.Store(token, login)
	return token, nil
}

func (a *Auth) Identify(token string) (string, bool) {
	value, ok := a.sessions.Load(token)
	if !ok {
		return "", false
	}
	return value.(string), true
}

func (a *Auth) Logout(token string) bool {
	_, ok := a.sessions.LoadAndDelete(token)
	return ok
}
