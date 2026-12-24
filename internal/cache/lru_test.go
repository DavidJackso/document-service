package cache

import (
	"errors"
	"testing"
)

func TestCache(t *testing.T) {
	c := New(6)
	loads := 0
	read := func(key, owner string) {
		t.Helper()
		v, err := c.Read(key, func() (Response, error) {
			loads++
			return Response{Owner: owner, Body: []byte(key)}, nil
		})
		if err != nil || string(v.Body) != key {
			t.Fatal(v, err)
		}
	}
	read("a", "1")
	read("b", "2")
	read("a", "1")
	read("c", "1")
	read("a", "1")
	if loads != 3 {
		t.Fatal("evicted recently used key")
	}
	read("b", "2")
	if loads != 4 {
		t.Fatal("expected miss")
	}
	c.Write("1", func() error { return errors.New("rollback") })
	read("a", "1")
	if loads != 4 {
		t.Fatal("failed write flushed cache")
	}
	c.Write("1", func() error { return nil })
	read("a", "1")
	read("b", "2")
	if loads != 5 {
		t.Fatal("invalidated wrong owner")
	}
}
