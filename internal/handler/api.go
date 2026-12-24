package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/DavidJackso/document-service/internal/cache"
	"github.com/DavidJackso/document-service/internal/domain"
	"github.com/DavidJackso/document-service/internal/middleware"
	"github.com/DavidJackso/document-service/internal/service"
)

type API struct {
	auth  *service.Auth
	docs  *service.Documents
	cache *cache.LRU
}
type object map[string]any

func New(auth *service.Auth, docs *service.Documents, c *cache.LRU) http.Handler {
	a := &API{auth, docs, c}
	mux := http.NewServeMux()
	protected := func(fn http.HandlerFunc) http.Handler {
		return middleware.Authenticate(auth.Identify, status(401), fn)
	}
	mux.HandleFunc("POST /api/register", a.account)
	mux.HandleFunc("POST /api/auth", a.account)
	mux.HandleFunc("DELETE /api/auth/{token}", a.logout)
	mux.HandleFunc("POST /api/docs", a.upload)
	mux.Handle("GET /api/docs", protected(a.read))
	mux.Handle("GET /api/docs/{id}", protected(a.read))
	mux.Handle("DELETE /api/docs/{id}", protected(a.delete))
	for _, path := range []string{"/api/register", "/api/auth", "/api/auth/{token}", "/api/docs", "/api/docs/{id}"} {
		mux.Handle(path, status(405))
	}
	mux.Handle("/", status(501))
	return middleware.Observe(mux, status(500))
}

func send(w http.ResponseWriter, r *http.Request, code int, v cache.Response) {
	w.Header().Set("Content-Type", v.Mime)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(v.Body)))
	w.WriteHeader(code)
	if r.Method != "HEAD" {
		w.Write(v.Body)
	}
}

func status(code int) http.HandlerFunc {
	b, _ := json.Marshal(object{"error": object{"code": code, "text": http.StatusText(code)}})
	return func(w http.ResponseWriter, r *http.Request) {
		send(w, r, code, cache.Response{Mime: "application/json", Body: b})
	}
}

func finish(w http.ResponseWriter, r *http.Request, data object, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalid):
		status(400)(w, r)
	case errors.Is(err, domain.ErrUnauthorized):
		status(401)(w, r)
	case errors.Is(err, domain.ErrForbidden):
		status(403)(w, r)
	case err != nil:
		status(500)(w, r)
	default:
		b, e := json.Marshal(data)
		if e != nil {
			status(500)(w, r)
			return
		}
		send(w, r, 200, cache.Response{Mime: "application/json", Body: b})
	}
}

func (a *API) account(w http.ResponseWriter, r *http.Request) {
	if r.ParseForm() != nil {
		status(400)(w, r)
		return
	}
	login, p := r.PostForm.Get("login"), r.PostForm.Get("pswd")
	if r.URL.Path == "/api/register" {
		err := a.auth.Register(r.Context(), r.PostForm.Get("token"), login, p)
		finish(w, r, object{"response": object{"login": login}}, err)
		return
	}
	token, err := a.auth.Login(r.Context(), login, p)
	finish(w, r, object{"response": object{"token": token}}, err)
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if !a.auth.Logout(token) {
		status(401)(w, r)
		return
	}
	finish(w, r, object{"response": object{token: true}}, nil)
}

func (a *API) delete(w http.ResponseWriter, r *http.Request) {
	user, id := middleware.User(r), r.PathValue("id")
	err := a.cache.Write(user, func() error { return a.docs.Delete(r.Context(), user, id) })
	finish(w, r, object{"response": object{id: true}}, err)
}

func (a *API) upload(w http.ResponseWriter, r *http.Request) {
	if r.ParseMultipartForm(4<<20) != nil {
		status(400)(w, r)
		return
	}
	defer r.MultipartForm.RemoveAll()
	var meta struct {
		domain.Document
		Token string
	}
	if json.Unmarshal([]byte(r.PostForm.Get("meta")), &meta) != nil {
		status(400)(w, r)
		return
	}
	user, ok := a.auth.Identify(meta.Token)
	if !ok {
		status(401)(w, r)
		return
	}
	u := domain.Upload{Document: meta.Document, JSON: []byte(r.PostForm.Get("json"))}
	data := object{}
	if len(u.JSON) > 0 {
		data["json"] = json.RawMessage(u.JSON)
	}
	if u.File {
		f, _, err := r.FormFile("file")
		if err != nil {
			status(400)(w, r)
			return
		}
		defer f.Close()
		const maxFile = 32 << 20
		u.Body, err = io.ReadAll(io.LimitReader(f, maxFile+1))
		if err != nil || len(u.Body) > maxFile {
			status(400)(w, r)
			return
		}
		data["file"] = u.Name
	} else if len(r.MultipartForm.File["file"]) != 0 {
		status(400)(w, r)
		return
	}
	err := a.cache.Write(user, func() error { return a.docs.Upload(r.Context(), user, u) })
	finish(w, r, object{"data": data}, err)
}

func (a *API) read(w http.ResponseWriter, r *http.Request) {
	user, id := middleware.User(r), r.PathValue("id")
	q := r.URL.Query()
	q.Del("token")
	key := user + "/" + strconv.Quote(id) + "?" + q.Encode()
	v, err := a.cache.Read(key, func() (cache.Response, error) {
		if id != "" {
			doc, err := a.docs.Get(r.Context(), user, id)
			if err != nil {
				return cache.Response{}, err
			}
			if !doc.File {
				doc.Body, err = json.Marshal(object{"data": json.RawMessage(doc.Body)})
			}
			return cache.Response{Owner: doc.Owner, Mime: doc.Mime, Body: doc.Body}, err
		}
		f := domain.Filter{Owner: q.Get("login"), Key: q.Get("key"), Value: q.Get("value"), Limit: q.Get("limit")}
		docs, err := a.docs.List(r.Context(), user, f)
		if err != nil {
			return cache.Response{}, err
		}
		if f.Owner == "" {
			f.Owner = user
		}
		body, err := json.Marshal(object{"data": object{"docs": docs}})
		return cache.Response{Owner: f.Owner, Mime: "application/json", Body: body}, err
	})
	if err != nil {
		finish(w, r, nil, err)
		return
	}
	send(w, r, 200, v)
}
