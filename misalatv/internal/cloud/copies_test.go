package cloud

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func write(s string) func(io.Writer) error {
	return func(w io.Writer) error { _, err := io.WriteString(w, s); return err }
}

func TestSealOpensOnlyWithItsCode(t *testing.T) {
	code, err := NewCode()
	if err != nil || len(code) != 29 {
		t.Fatalf("%q %v", code, err)
	}
	secret := strings.Repeat("Overkill S2 E3 ", 200)
	sealed, err := Seal(code, write(secret))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("Overkill")) {
		t.Fatal("a title can be read in the sealed copy")
	}
	var out bytes.Buffer
	// typed by hand: small letters, spaces for dashes
	if err := Open(" "+strings.ToLower(strings.ReplaceAll(code, "-", " ")), sealed, &out); err != nil || out.String() != secret {
		t.Fatalf("does not open with its own code: %v", err)
	}
	other, _ := NewCode()
	out.Reset()
	if err := Open(other, sealed, &out); !errors.Is(err, ErrWrongCode) || out.Len() > 0 {
		t.Fatalf("another code: %v, %d bytes", err, out.Len())
	}
	for _, i := range []int{0, 10, 45, 60, len(sealed) - 1} { // magic, salt, nonce, data, tag
		bad := bytes.Clone(sealed)
		bad[i] ^= 1
		out.Reset()
		if err := Open(code, bad, &out); err == nil || out.Len() > 0 {
			t.Fatalf("a changed byte %d went unnoticed", i)
		}
	}
	if err := Open(code, sealed[:40], &out); !errors.Is(err, ErrDamaged) {
		t.Fatalf("cut short: %v", err)
	}
	again, _ := Seal(code, write(secret))
	if bytes.Equal(again, sealed) {
		t.Fatal("two copies sealed alike")
	}
}

func TestReadCodeNoticesASlip(t *testing.T) {
	code, _ := NewCode()
	b := []byte(strings.ReplaceAll(code, "-", ""))
	for i := range b {
		for _, l := range []byte(codeLetters) {
			if l == b[i] {
				continue
			}
			c := bytes.Clone(b)
			c[i] = l
			if _, err := ReadCode(string(c)); err == nil {
				t.Fatalf("letter %d changed to %c went unnoticed", i, l)
			}
		}
	}
	for i := 0; i+2 < len(b); i++ {
		if b[i] == b[i+1] {
			continue
		}
		c := bytes.Clone(b)
		c[i], c[i+1] = c[i+1], c[i]
		if _, err := ReadCode(string(c)); err == nil {
			t.Fatalf("letters %d and %d swapped went unnoticed", i, i+1)
		}
	}
	for _, s := range []string{"", "ABC", code + "A", strings.Replace(code, code[:1], "0", 1), "ñ" + code[1:]} {
		if _, err := ReadCode(s); !errors.Is(err, ErrCode) {
			t.Errorf("%q: %v", s, err)
		}
	}
}

// copyCloud keeps the last copy and checks what is signed as the Worker does.
type copyCloud struct {
	pub    ed25519.PublicKey
	data   string
	status int
	asked  []string
}

func (f *copyCloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	q := r.URL.Query()
	var in struct {
		Copy string `json:"copy"`
	}
	action := "copies"
	switch r.URL.Path {
	case "/connector/copy":
		sum := sha256.Sum256(body)
		action = "copy:" + b64.EncodeToString(sum[:])
	case "/connector/copies/get":
		json.Unmarshal(body, &in)
		action = "copy-get:" + in.Copy
	case "/connector/copies/delete":
		json.Unmarshal(body, &in)
		action = "copy-delete:" + in.Copy
	}
	sig, _ := b64.DecodeString(q.Get("sig"))
	if !ed25519.Verify(f.pub, []byte("misalatv:"+action+":"+q.Get("id")+":"+q.Get("ts")), sig) {
		http.Error(w, `{"error":"bad signature"}`, 401)
		return
	}
	f.asked = append(f.asked, r.URL.Path)
	if f.status != 0 {
		w.WriteHeader(f.status)
		io.WriteString(w, `{"error":"no room"}`)
		return
	}
	switch r.URL.Path {
	case "/connector/copy":
		f.data = string(body)
		io.WriteString(w, `{"ok":true}`)
	case "/connector/copies":
		io.WriteString(w, `{"copies":[{"id":"a","connector":"c1","name":"Titan","size":10,"created_at":1000},{"id":"b","connector":"old","name":"Old","size":9,"created_at":500}]}`)
	case "/connector/copies/get":
		json.NewEncoder(w).Encode(map[string]string{"data": f.data})
	default:
		io.WriteString(w, `{"ok":true}`)
	}
}

func newCopies(t *testing.T, f *copyCloud) (*Copies, *memSettings) {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	set := &memSettings{m: map[string]string{keyConnector: "c1"}}
	l := &Link{URL: srv.URL, DataDir: t.TempDir(), Settings: set}
	k, err := l.key()
	if err != nil {
		t.Fatal(err)
	}
	f.pub = k.Public().(ed25519.PublicKey)
	return &Copies{Link: l, Snapshot: func(_ context.Context, w io.Writer) error { return write("the history")(w) }}, set
}

func TestCopiesAreOffUntilTurnedOn(t *testing.T) {
	ctx, f := context.Background(), &copyCloud{}
	c, set := newCopies(t, f)
	if c.due(ctx, time.Now()) || c.Now(ctx) == nil || len(f.asked) > 0 {
		t.Fatal("something left the computer before it was turned on")
	}
	if err := c.TurnOn(ctx); err == nil {
		t.Fatal("on before the code was seen")
	}
	code, _ := c.Code(ctx)
	if again, _ := c.Code(ctx); again != code {
		t.Fatal("the code changes each time")
	}
	set.Delete(ctx, keyConnector)
	if err := c.TurnOn(ctx); !errors.Is(err, ErrNotLinked) {
		t.Fatalf("on without an account: %v", err)
	}
}

func TestCopyThereAndBack(t *testing.T) {
	ctx, f := context.Background(), &copyCloud{}
	c, set := newCopies(t, f)
	code, _ := c.Code(ctx)
	if err := c.TurnOn(ctx); err != nil || !c.due(ctx, time.Now()) {
		t.Fatalf("%v, due %v", err, c.due(ctx, time.Now()))
	}
	if err := c.Now(ctx); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.data, "history") || strings.Contains(f.data, code) {
		t.Fatal("the cloud got something it can read")
	}
	if c.due(ctx, time.Now().Add(23*time.Hour)) || !c.due(ctx, time.Now().Add(25*time.Hour)) {
		t.Fatal("not once a day")
	}
	list, err := c.List(ctx)
	if err != nil || len(list) != 2 || !list[0].Here || list[1].Here {
		t.Fatalf("%+v %v", list, err)
	}
	// another computer of the account: the code is typed, and kept there
	set.Delete(ctx, keyCopyCode)
	var out bytes.Buffer
	wrong, _ := NewCode()
	if err := c.Fetch(ctx, "a", wrong, &out); !errors.Is(err, ErrWrongCode) || set.Get(ctx, keyCopyCode) != "" {
		t.Fatalf("wrong code: %v", err)
	}
	if err := c.Fetch(ctx, "a", strings.ToLower(code), &out); err != nil || out.String() != "the history" {
		t.Fatalf("%q %v", out.String(), err)
	}
	if set.Get(ctx, keyCopyCode) != code {
		t.Fatal("the code that worked was not kept")
	}

	f.status = 507
	if err := c.Now(ctx); err == nil || c.State(ctx).Error != "no room" {
		t.Fatalf("a failure is not shown: %+v", c.State(ctx))
	}
	f.status = 0
	if err := c.DeleteAll(ctx); err != nil {
		t.Fatal(err)
	}
	if st := c.State(ctx); st.On || st.HasCode || !st.Last.IsZero() || st.Error != "" {
		t.Fatalf("after deleting them: %+v", st)
	}
}

// Leaving the account stops the copies: the next account is asked again.
func TestUnlinkStopsTheCopies(t *testing.T) {
	ctx, f := context.Background(), &copyCloud{}
	c, _ := newCopies(t, f)
	code, _ := c.Code(ctx)
	c.TurnOn(ctx)
	if err := c.Link.Unlink(ctx); err != nil && c.State(ctx).Linked {
		t.Fatal(err)
	}
	if st := c.State(ctx); st.On || st.Linked {
		t.Fatalf("still on: %+v", st)
	}
	if again, _ := c.Code(ctx); again != code {
		t.Fatal("the code of the copies kept there was lost")
	}
}
