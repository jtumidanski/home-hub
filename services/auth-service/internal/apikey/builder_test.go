package apikey

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/jtumidanski/home-hub/shared/go/auth"
)

func validBuilder() *Builder {
	return NewBuilder().
		SetId(uuid.New()).
		SetTenantId(uuid.New()).
		SetHouseholdId(uuid.New()).
		SetUserId(uuid.New()).
		SetName("Claude Code").
		SetKeyHash(hashKey("x")).
		SetKeyPrefix("hh_1a2b3c4d").
		SetAccessLevel(auth.AccessRead)
}

func TestBuilder(t *testing.T) {
	if _, err := validBuilder().Build(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for name, tc := range map[string]struct {
		b    *Builder
		want error
	}{
		"tenant":       {validBuilder().SetTenantId(uuid.Nil), ErrTenantIDRequired},
		"household":    {validBuilder().SetHouseholdId(uuid.Nil), ErrHouseholdIDRequired},
		"user":         {validBuilder().SetUserId(uuid.Nil), ErrUserIDRequired},
		"empty name":   {validBuilder().SetName(""), ErrInvalidName},
		"long name":    {validBuilder().SetName(strings.Repeat("a", 101)), ErrInvalidName},
		"hash":         {validBuilder().SetKeyHash(""), ErrKeyHashRequired},
		"prefix":       {validBuilder().SetKeyPrefix(""), ErrKeyPrefixRequired},
		"access level": {validBuilder().SetAccessLevel("admin"), ErrInvalidAccessLevel},
	} {
		if _, err := tc.b.Build(); !errors.Is(err, tc.want) {
			t.Errorf("%s: err %v, want %v", name, err, tc.want)
		}
	}
}

func TestStatus(t *testing.T) {
	now := time.Now().UTC()
	before, after := now.Add(-time.Second), now.Add(time.Second)
	for name, tc := range map[string]struct {
		expiresAt, revokedAt *time.Time
		want                 Status
	}{
		"never expires":        {want: StatusActive},
		"not yet expired":      {expiresAt: &after, want: StatusActive},
		"expiry instant":       {expiresAt: &now, want: StatusExpired},
		"past expiry":          {expiresAt: &before, want: StatusExpired},
		"revoked":              {revokedAt: &before, want: StatusRevoked},
		"revoked over expired": {expiresAt: &before, revokedAt: &before, want: StatusRevoked},
	} {
		m, err := validBuilder().SetExpiresAt(tc.expiresAt).SetRevokedAt(tc.revokedAt).Build()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := m.Status(now); got != tc.want {
			t.Errorf("%s: status %q, want %q", name, got, tc.want)
		}
	}
}

func TestKeyGeneration(t *testing.T) {
	a, err := generateKey()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	b, err := generateKey()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if a == b || !validFormat(a) || !validFormat(b) {
		t.Error("keys must be distinct and well formed")
	}
	for _, bad := range []string{"", "hh_", a[:len(a)-1], a + "0", "HH_" + a[3:], "hh_" + strings.Repeat("A", 64), "hh_" + strings.Repeat("g", 64), a + "\n", " " + a} {
		if validFormat(bad) {
			t.Errorf("validFormat accepted a malformed key of length %d", len(bad))
		}
	}
	// SHA-256 of "abc".
	if got := hashKey("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("hashKey = %q", got)
	}
}
