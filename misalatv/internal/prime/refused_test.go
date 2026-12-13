package prime

import (
	"fmt"
	"net/url"
	"testing"
)

// A refusal says nothing about the session: only one just signed in to is
// kept on it, never one taken again from the browser.
func TestARefusalIsNoConnection(t *testing.T) {
	refused := fmt.Errorf("%w (HTTP 503)", ErrRefused)
	if keepSigned(refused, false) {
		t.Error("an old session counts as connected on a 503")
	}
	if !keepSigned(refused, true) {
		t.Error("a session just signed in to is dropped on a 503")
	}
	if keepSigned(ErrSignedOut, true) {
		t.Error("a signed-out session is kept")
	}
}

// The log line says what the sign-in page asks for, never a value.
func TestSignInAsksHasNoValues(t *testing.T) {
	u, _ := url.Parse("https://www.amazon.com.mx/ap/signin?openid.pape.max_auth_age=0&openid.return_to=https%3A%2F%2Fx%2F%3Ftoken%3DSECRET")
	got := signInAsks(u, []byte(`<input type="hidden" name="appActionToken" value="SECRET"/><input name="email" value="me@example.com"><input name="email">`))
	if got != "max_auth_age=0 appActionToken email" {
		t.Errorf("%q", got)
	}
}
