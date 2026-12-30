package lyrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseLRCMultipleAndWords(t *testing.T) {
	got := ParseLRC("[00:01.50][00:02.000]hello\n[00:03]world")
	if len(got) != 3 || got[0].At != 1500*time.Millisecond || got[1].At != 2*time.Second || got[0].Text != "hello" {
		t.Fatalf("unexpected lines: %#v", got)
	}
	if got[0].End != 2*time.Second {
		t.Fatalf("end=%v", got[0].End)
	}
}

func TestHTTPGetContextAndMissing(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }))
	defer ts.Close()
	_, e := HTTPGet(context.Background(), ts.Client(), ts.URL, nil)
	if e == nil || e.Error() != "lyrics not found (HTTP 404)" {
		t.Fatalf("error=%v", e)
	}
}
func TestSelectMissing(t *testing.T) {
	r, e := Select(context.Background(), nil, "x")
	if e != nil || r.Status != StatusMissing {
		t.Fatalf("%+v %v", r, e)
	}
}
