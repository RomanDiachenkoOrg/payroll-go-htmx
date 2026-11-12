package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("Passw0rd!")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		password string
		ok       bool
	}{
		{"Passw0rd!", true},
		{"passw0rd!", false},
		{"", false},
	}
	for _, tt := range tests {
		err := CheckPassword(hash, tt.password)
		if (err == nil) != tt.ok {
			t.Errorf("CheckPassword(%q) err = %v, want ok=%v", tt.password, err, tt.ok)
		}
	}
}

func TestSessionCookie(t *testing.T) {
	m := NewManager("test-secret", time.Hour, false)
	rec := httptest.NewRecorder()
	if err := m.Start(rec, 42); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range rec.Result().Cookies() {
		req.AddCookie(c)
	}
	s, ok := m.Load(req)
	if !ok || s.UserID != 42 {
		t.Fatalf("Load() = %+v, %v", s, ok)
	}

	// A cookie from a manager with a different secret must be rejected.
	other := NewManager("other-secret", time.Hour, false)
	if _, ok := other.Load(req); ok {
		t.Fatal("expected session from a different key to be rejected")
	}
}

func TestSessionExpiry(t *testing.T) {
	m := NewManager("test-secret", time.Hour, false)
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return start }
	rec := httptest.NewRecorder()
	_ = m.Start(rec, 7)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range rec.Result().Cookies() {
		req.AddCookie(c)
	}
	m.now = func() time.Time { return start.Add(2 * time.Hour) }
	if _, ok := m.Load(req); ok {
		t.Fatal("expected expired session to be rejected")
	}
}

func TestFlash(t *testing.T) {
	m := NewManager("s", time.Hour, false)
	rec := httptest.NewRecorder()
	m.SetFlash(rec, "success", "Saved.")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range rec.Result().Cookies() {
		req.AddCookie(c)
	}
	f := m.PopFlash(httptest.NewRecorder(), req)
	if f == nil || f.Message != "Saved." || f.Kind != "success" {
		t.Fatalf("PopFlash() = %+v", f)
	}
}
