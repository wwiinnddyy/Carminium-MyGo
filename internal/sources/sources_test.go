package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSubsonicAuthQuery(t *testing.T) {
	s := NewSubsonic("example.test", "alice", "secret")
	u, _ := url.Parse(s.BuildURL("search3", url.Values{"query": {"a b"}}))
	q := u.Query()
	if q.Get("u") != "alice" || q.Get("query") != "a b" || q.Get("t") == "" || q.Get("s") == "" {
		t.Fatalf("query=%v", q)
	}
	if strings.Contains(s.BuildURL("ping", nil), "secret") {
		t.Fatal("password leaked")
	}
}
func TestSubsonicSearchConstruction(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/search3.view" {
			t.Fatalf("path %s", r.URL.Path)
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.WriteHeader(200)
		w.Write([]byte("not gzip"))
	}))
	defer ts.Close()
	s := NewSubsonic(ts.URL, "u", "p")
	_, e := s.Search(context.Background(), "x")
	if e == nil {
		t.Fatal("expected malformed gzip error")
	}
}
