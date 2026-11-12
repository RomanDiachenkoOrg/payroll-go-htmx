// Package auth handles password hashing and signed, encrypted session cookies.
package auth

import (
	"crypto/sha256"
	"net/http"
	"time"

	"github.com/gorilla/securecookie"
)

const (
	sessionCookie = "payroll_session"
	flashCookie   = "payroll_flash"
)

// Session is the payload stored in the session cookie.
type Session struct {
	UserID    int64
	ExpiresAt int64
}

// Flash is a one-shot message shown after a redirect.
type Flash struct {
	Kind    string // success, error, info
	Message string
}

// Manager issues and validates session cookies.
type Manager struct {
	codec  *securecookie.SecureCookie
	ttl    time.Duration
	secure bool
	now    func() time.Time
}

// NewManager derives hash and block keys from secret. An empty secret
// generates random keys, which invalidates sessions on restart.
func NewManager(secret string, ttl time.Duration, secure bool) *Manager {
	var hashKey, blockKey []byte
	if secret == "" {
		hashKey = securecookie.GenerateRandomKey(32)
		blockKey = securecookie.GenerateRandomKey(32)
	} else {
		h := sha256.Sum256([]byte("hash:" + secret))
		b := sha256.Sum256([]byte("block:" + secret))
		hashKey, blockKey = h[:], b[:]
	}
	codec := securecookie.New(hashKey, blockKey)
	codec.MaxAge(int(ttl.Seconds()))
	return &Manager{codec: codec, ttl: ttl, secure: secure, now: time.Now}
}

func (m *Manager) cookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	}
}

// Start writes a new session cookie for the user.
func (m *Manager) Start(w http.ResponseWriter, userID int64) error {
	s := Session{UserID: userID, ExpiresAt: m.now().Add(m.ttl).Unix()}
	v, err := m.codec.Encode(sessionCookie, s)
	if err != nil {
		return err
	}
	http.SetCookie(w, m.cookie(sessionCookie, v, int(m.ttl.Seconds())))
	return nil
}

// Load returns the session from the request if it is present and valid.
func (m *Manager) Load(r *http.Request) (Session, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return Session{}, false
	}
	var s Session
	if err := m.codec.Decode(sessionCookie, c.Value, &s); err != nil {
		return Session{}, false
	}
	if s.ExpiresAt < m.now().Unix() {
		return Session{}, false
	}
	return s, true
}

// Destroy clears the session cookie.
func (m *Manager) Destroy(w http.ResponseWriter) {
	http.SetCookie(w, m.cookie(sessionCookie, "", -1))
}

// SetFlash stores a message for the next request.
func (m *Manager) SetFlash(w http.ResponseWriter, kind, msg string) {
	v, err := m.codec.Encode(flashCookie, Flash{Kind: kind, Message: msg})
	if err != nil {
		return
	}
	http.SetCookie(w, m.cookie(flashCookie, v, 60))
}

// PopFlash reads and clears the pending flash message.
func (m *Manager) PopFlash(w http.ResponseWriter, r *http.Request) *Flash {
	c, err := r.Cookie(flashCookie)
	if err != nil {
		return nil
	}
	http.SetCookie(w, m.cookie(flashCookie, "", -1))
	var f Flash
	if err := m.codec.Decode(flashCookie, c.Value, &f); err != nil {
		return nil
	}
	return &f
}
