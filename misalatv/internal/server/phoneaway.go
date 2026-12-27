package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/ALi3naTEd0/misalatv/internal/cloud"
)

// The phone app's widget away from home reads what plays and Up next
// through misala.tv's relay (cloud.PhonePath). It does not send the phone's
// token that way: it sends a key made from it, good only for those two
// reads and only through the relay. Unlinking the phone ends both.

// relayPhone is the address a request of the widget has (cloud/relay.go).
const relayPhone = "relay-phone"

// awayKey is the widget's key for the app whose token has this hash
// (hashToken). The phone makes the same one (Secure.awayKey).
func awayKey(tokenHash string) string {
	m := hmac.New(sha256.New, []byte(tokenHash))
	m.Write([]byte("misalatv-away"))
	return hex.EncodeToString(m.Sum(nil))
}

// awayPhone is the phone whose key the request carries, "" if none.
func (s *Server) awayPhone(r *http.Request) string {
	key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if key == "" {
		return ""
	}
	s.tvMu.Lock()
	apps := s.tvApps(r.Context())
	s.tvMu.Unlock()
	for hash, name := range apps {
		if subtle.ConstantTimeCompare([]byte(awayKey(hash)), []byte(key)) == 1 && s.deviceKind(name) == "phoneapp" {
			return name
		}
	}
	return ""
}

// awayGate is what the relay's requests go through: the widget's need its
// key, as no account vouches for them.
func (s *Server) awayGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RemoteAddr == relayPhone && (!cloud.PhonePath(r.Method, r.URL.Path) || s.awayPhone(r) == "") {
			http.Error(w, "this phone is not linked: link it again from the app", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
