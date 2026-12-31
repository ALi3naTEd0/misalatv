package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"strings"
	"time"
)

// A server with no screen (a NAS, a container, Home Assistant) has nobody
// to approve the first phone or laptop, and not all of them offer a
// terminal for `misalatv allow`. They all show the program's log, so a
// server open to the network writes a key there when it starts: whoever
// reads the log is its owner. It lets one device in and is then gone; the
// others are approved from that device, as always.

const (
	logKeyLetters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789" // none that look alike
	logKeyLen     = 8
	logKeyTries   = 10 // wrong ones in a minute, from everybody together
)

// newLogKey makes the key and returns it as it is shown (ABCD-2345).
func (rm *remote) newLogKey() string {
	b := make([]byte, logKeyLen)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(logKeyLetters))))
		if err != nil {
			return ""
		}
		b[i] = logKeyLetters[n.Int64()]
	}
	rm.mu.Lock()
	rm.logKey = string(b)
	rm.mu.Unlock()
	return string(b[:4]) + "-" + string(b[4:])
}

// takesKeyLocked says the device asking may use the key: there is one, and
// the device is on the network (never through misala.tv's relay).
func (rm *remote) takesKeyLocked(r *http.Request) bool {
	return rm.logKey != "" && net.ParseIP(hostPart(r.RemoteAddr)) != nil
}

// useKey lets in the waiting device that typed the key from the log.
func (rm *remote) useKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	key := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(req.Key))
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.expireLocked()
	p := rm.pending[r.PathValue("id")]
	if p == nil || p.Kind != "" || p.state != "waiting" {
		http.Error(w, "that request is gone; reload the page", http.StatusNotFound)
		return
	}
	if !rm.takesKeyLocked(r) {
		http.Error(w, "the key was used already: allow this device from the one that is in, or restart misala.tv for a new key", http.StatusForbidden)
		return
	}
	if now := time.Now(); now.Sub(rm.keySince) > time.Minute {
		rm.keySince, rm.keyWrong = now, 0
	}
	if rm.keyWrong >= logKeyTries {
		http.Error(w, "too many wrong keys; try again in a minute", http.StatusTooManyRequests)
		return
	}
	if subtle.ConstantTimeCompare([]byte(key), []byte(rm.logKey)) != 1 {
		rm.keyWrong++
		http.Error(w, "that is not the key; use the last one in the log", http.StatusForbidden)
		return
	}
	rm.logKey = ""
	rm.admitLocked(p)
	writeJSONResp(w, map[string]string{"state": p.state})
}
