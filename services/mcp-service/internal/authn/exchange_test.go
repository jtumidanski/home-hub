package authn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	testInternalToken = "internal-secret-token"
	testJWT           = "header.payload.signature"
)

var testKey = "hh_" + strings.Repeat("0123456789abcdef", 4)

func exchangeBody() map[string]any {
	return map[string]any{
		"token":            testJWT,
		"token_expires_at": "2026-01-01T00:01:00Z",
		"key_id":           uuid.NewString(),
		"user_id":          uuid.NewString(),
		"tenant_id":        uuid.NewString(),
		"household_id":     uuid.NewString(),
		"access_level":     "read_write",
		"key_expires_at":   "2027-02-03T04:05:06Z",
	}
}

func stubAuthService(t *testing.T, h http.HandlerFunc) *HTTPExchanger {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewHTTPExchanger(srv.URL, testInternalToken)
}

func answer(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func answerJSON(t *testing.T, body map[string]any) http.HandlerFunc {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return answer(http.StatusOK, string(raw))
}

func assertNoSecrets(t *testing.T, s string) {
	t.Helper()
	for _, secret := range []string{testKey, testInternalToken, testJWT} {
		if strings.Contains(s, secret) {
			t.Fatalf("secret %q leaked in %q", secret, s)
		}
	}
}

func assertExchangeError(t *testing.T, ex *HTTPExchanger, want error) {
	t.Helper()
	p, err := ex.Exchange(context.Background(), testKey)
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	if p != (Principal{}) {
		t.Fatalf("principal = %v, want zero", p)
	}
	assertNoSecrets(t, fmt.Sprintf("%v %+v", err, err))
}

func TestExchangeMapsEveryField(t *testing.T) {
	body := exchangeBody()
	ex := stubAuthService(t, answerJSON(t, body))

	p, err := ex.Exchange(context.Background(), testKey)
	if err != nil {
		t.Fatal(err)
	}
	if p.Token != testJWT || p.AccessLevel != "read_write" {
		t.Fatalf("token/access = %q/%q", p.Token, p.AccessLevel)
	}
	for name, got := range map[string]uuid.UUID{
		"key_id": p.KeyID, "user_id": p.UserID, "tenant_id": p.TenantID, "household_id": p.HouseholdID,
	} {
		if got.String() != body[name] {
			t.Errorf("%s = %s, want %s", name, got, body[name])
		}
	}
	want := time.Date(2027, 2, 3, 4, 5, 6, 0, time.UTC)
	if p.KeyExpiresAt == nil || !p.KeyExpiresAt.Equal(want) {
		t.Fatalf("key expires at = %v, want %v", p.KeyExpiresAt, want)
	}
}

func TestExchangeAcceptsAKeyWithoutExpiry(t *testing.T) {
	body := exchangeBody()
	body["key_expires_at"] = nil
	body["access_level"] = "read"
	ex := stubAuthService(t, answerJSON(t, body))

	p, err := ex.Exchange(context.Background(), testKey)
	if err != nil {
		t.Fatal(err)
	}
	if p.KeyExpiresAt != nil || p.CanWrite() {
		t.Fatalf("expiry = %v, can write = %v", p.KeyExpiresAt, p.CanWrite())
	}
}

func TestExchangeRequestCarriesTheKeyOnlyInTheBody(t *testing.T) {
	ok := answerJSON(t, exchangeBody())
	ex := stubAuthService(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.String() != "/internal/api-keys/exchange" {
			t.Errorf("request = %s %s", r.Method, r.URL)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+testInternalToken {
			t.Errorf("authorization = %q", got)
		}
		if got := string(body); got != `{"key":"`+testKey+`"}` {
			t.Errorf("body = %q", got)
		}
		if headers := fmt.Sprint(r.Header); strings.Contains(headers, testKey) {
			t.Errorf("key in headers: %s", headers)
		}
		ok(w, r)
	})

	if _, err := ex.Exchange(context.Background(), testKey); err != nil {
		t.Fatal(err)
	}
}

func TestExchangeRefusedKey(t *testing.T) {
	assertExchangeError(t, stubAuthService(t, answer(http.StatusUnauthorized, `{}`)), ErrUnauthorized)
}

func TestExchangeUnavailable(t *testing.T) {
	valid, err := json.Marshal(exchangeBody())
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]http.HandlerFunc{
		"500":              answer(http.StatusInternalServerError, "boom"),
		"503":              answer(http.StatusServiceUnavailable, "{}"),
		"201":              answer(http.StatusCreated, string(valid)),
		"undecodable body": answer(http.StatusOK, testJWT),
		"empty body":       answer(http.StatusOK, ""),
		"oversized body":   answer(http.StatusOK, string(valid)+strings.Repeat(" ", 64<<10)),
	}
	for name, change := range map[string][2]any{
		"empty token":          {"token", ""},
		"nil key id":           {"key_id", uuid.Nil.String()},
		"nil user id":          {"user_id", uuid.Nil.String()},
		"nil tenant id":        {"tenant_id", uuid.Nil.String()},
		"nil household id":     {"household_id", uuid.Nil.String()},
		"unknown access level": {"access_level", "admin"},
		"no access level":      {"access_level", ""},
	} {
		body := exchangeBody()
		body[change[0].(string)] = change[1]
		cases[name] = answerJSON(t, body)
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			assertExchangeError(t, stubAuthService(t, h), ErrUnavailable)
		})
	}
}

func TestExchangeDefaultTimeout(t *testing.T) {
	if got := NewHTTPExchanger("http://auth", testInternalToken).timeout; got != 2*time.Second {
		t.Fatalf("timeout = %v, want 2s", got)
	}
}

func TestExchangeTimeout(t *testing.T) {
	release := make(chan struct{})
	ex := stubAuthService(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	ex.timeout = 20 * time.Millisecond

	assertExchangeError(t, ex, ErrUnavailable)
}

func TestExchangeConnectionFailure(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()

	assertExchangeError(t, NewHTTPExchanger(srv.URL, testInternalToken), ErrUnavailable)
}

func TestExchangeDoesNotFollowRedirects(t *testing.T) {
	followed := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	t.Cleanup(target.Close)
	ex := stubAuthService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	})

	assertExchangeError(t, ex, ErrUnavailable)
	if followed {
		t.Fatal("redirect was followed, resending the key")
	}
}
