package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLANOnly(t *testing.T) {
	s := &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ok := s.lanOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for addr, want := range map[string]int{
		"127.0.0.1:5000":     http.StatusNoContent,
		"[::1]:5000":         http.StatusNoContent,
		"192.168.1.20:5000":  http.StatusNoContent,
		"10.0.0.7:5000":      http.StatusNoContent,
		"172.16.3.4:5000":    http.StatusNoContent,
		"[fe80::1]:5000":     http.StatusNoContent,
		"[fd00::1]:5000":     http.StatusNoContent,
		"8.8.8.8:5000":       http.StatusForbidden,
		"[2001:db8::1]:5000": http.StatusForbidden,
		"garbage":            http.StatusForbidden,
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/profiles", nil)
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		ok.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s: %d, want %d", addr, w.Code, want)
		}
	}
	s.AllowRemote = true
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "8.8.8.8:1"
	w := httptest.NewRecorder()
	s.lanOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })).ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Errorf("AllowRemote: %d", w.Code)
	}
}

func TestImageNames(t *testing.T) {
	for name, ok := range map[string]bool{
		"poster.jpg": true, "poster-400.jpg": true, "logo-200.png": true, "still.jpg": true, "photo-200.jpg": true,
		"meta.json": false, "../meta.json": false, "poster.jpg/..": false, "video.mp4": false, "poster-1.jpg": false,
		"img/poster-400.jpg": false, "poster.gif": false,
	} {
		if got := reImage.MatchString(name); got != ok {
			t.Errorf("%q: %v", name, got)
		}
	}
}

func TestIconOK(t *testing.T) {
	for icon, ok := range map[string]bool{
		"": true, "🦊": true, "🧙‍♀️": true, "👍🏽": true, "⭐": true,
		"A": false, "ab": false, "🦊 x": false, "<b>": false, "5": false, "א": false,
		"🦊🦊🦊🦊🦊🦊🦊🦊🦊": false, // more than 32 bytes
	} {
		if got := iconOK(icon); got != ok {
			t.Errorf("iconOK(%q) = %v", icon, got)
		}
	}
}
