package cloud

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// Notice is one notification for the phone app, sent through misala.tv
// (Firebase Cloud Messaging) so it arrives away from home and with the app
// asleep. ID is the key the app's own check uses, so it is not shown twice.
type Notice struct {
	Kind  string `json:"kind"` // ask | episode
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Push sends notices to the phones with these FCM tokens. It returns the
// tokens misala.tv says are gone (the app uninstalled, or a new token), to
// forget. The signature covers the payload, so it cannot be reused for
// other notices or other phones.
func (l *Link) Push(ctx context.Context, tokens []string, notices []Notice) ([]string, error) {
	id := l.Settings.Get(ctx, keyConnector)
	if id == "" {
		return nil, errors.New("not linked")
	}
	priv, err := l.key()
	if err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(map[string]any{"tokens": tokens, "notices": notices})
	sum := sha256.Sum256(payload)
	ts := time.Now().UnixMilli()
	sig := ed25519.Sign(priv, []byte("misalatv:push:"+b64.EncodeToString(sum[:])+":"+id+":"+strconv.FormatInt(ts, 10)))
	var r struct {
		Linked *bool    `json:"linked"`
		Sent   int      `json:"sent"`
		Gone   []string `json:"gone"`
	}
	if err := l.post(ctx, "/connector/push", map[string]any{"id": id, "ts": ts, "sig": b64.EncodeToString(sig), "payload": string(payload)}, &r); err != nil {
		return nil, err
	}
	if r.Linked != nil && !*r.Linked {
		return nil, errors.New("this MiSalaTV was removed from the account")
	}
	return r.Gone, nil
}
