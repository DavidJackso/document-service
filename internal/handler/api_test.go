package handler

import (
	"bytes"
	"encoding/json"
	"github.com/DavidJackso/document-service/internal/cache"
	"github.com/DavidJackso/document-service/internal/domain"
	"github.com/DavidJackso/document-service/internal/repository"
	"github.com/DavidJackso/document-service/internal/service"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestAPI(t *testing.T) {
	db, err := repository.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := New(service.NewAuth(db, "admin"), service.NewDocuments(db), cache.New(64<<20))
	call := func(method, path, typ, body string, status int) string {
		r := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", typ)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != status || method == "HEAD" && w.Body.Len() != 0 {
			t.Errorf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	account := func(name string) string {
		form := "login=" + name + "&pswd=Safe123!&token=admin"
		typ := "application/x-www-form-urlencoded"
		call("POST", "register", typ, form, 200)
		var resp struct{ Response struct{ Token string } }
		if json.Unmarshal([]byte(call("POST", "auth", typ, form, 200)), &resp) != nil || resp.Response.Token == "" {
			t.Fatal("auth")
		}
		return resp.Response.Token
	}
	a, b := account("owner001"), account("guest001")
	list := "docs?login=owner001&token=" + b
	empty := call("GET", list, "", "", 200)
	upload := func(name string, grant, public, file bool) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		meta := object{"token": a, "name": name, "public": public, "file": file, "mime": "text/plain"}
		if grant {
			meta["grant"] = []string{"guest001"}
		}
		m, _ := json.Marshal(meta)
		writer.WriteField("meta", string(m))
		writer.WriteField("json", `{"x":1}`)
		if file {
			part, _ := writer.CreateFormFile("file", name)
			part.Write([]byte("hello"))
		}
		writer.Close()
		call("POST", "docs", writer.FormDataContentType(), buf.String(), 200)
	}
	upload("secret", false, false, false)
	upload("shared", true, false, true)
	upload("open", false, true, false)
	docs := func(path string) []domain.Document {
		var out struct {
			Data struct{ Docs []domain.Document }
		}
		if json.Unmarshal([]byte(call("GET", path, "", "", 200)), &out) != nil {
			t.Fatal("invalid list")
		}
		return out.Data.Docs
	}
	visible := docs(list)
	if len(visible) != 2 || visible[0].Name != "open" || len(docs(list+"&key=file&value=true&limit=1")) != 1 {
		t.Fatal(visible)
	}
	secret := docs("docs?token=" + a + "&key=name&value=secret")[0]
	call("GET", "docs/"+secret.ID+"?token="+b, "", "", 403)
	if call("GET", "docs/"+visible[0].ID+"?token="+b, "", "", 200) != `{"data":{"x":1}}` {
		t.Fatal("json")
	}
	path := "docs/" + visible[1].ID + "?token="
	call("HEAD", path+b, "", "", 200)
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if call("GET", path+b, "", "", 200) != "hello" {
				t.Error("file")
			}
		}()
	}
	wg.Wait()
	call("DELETE", path+b, "", "", 403)
	call("DELETE", path+a, "", "", 200)
	call("GET", path+b, "", "", 400)
	if len(docs(list)) != 1 || empty != `{"data":{"docs":[]}}` {
		t.Fatal("stale list")
	}
	call("DELETE", "auth/"+b, "", "", 200)
	call("HEAD", list, "", "", 401)
	call("GET", list, "", "", 401)
}
