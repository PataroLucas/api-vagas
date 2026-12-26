package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalServer(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	t.Setenv("VAGAS_CONTAINER", "")
	s := newServer(ok)
	if s.Addr != "127.0.0.1:8080" {
		t.Fatalf("native listener %q", s.Addr)
	}
	for _, tc := range []struct {
		host, origin string
		want         int
	}{
		{"127.0.0.1:8080", "", 204},
		{"localhost:18080", "http://localhost:18080", 204},
		{"127.0.0.1:8080", "https://other.example", 403},
		{"other.example:8080", "", 403},
	} {
		req := httptest.NewRequest("POST", "http://"+tc.host+"/api/v1/opening", nil)
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		s.Handler.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("host %q origin %q: got %d want %d", tc.host, tc.origin, w.Code, tc.want)
		}
	}
	t.Setenv("VAGAS_CONTAINER", "1")
	if addr := newServer(ok).Addr; addr != "0.0.0.0:8080" {
		t.Fatalf("container listener %q", addr)
	}
}
