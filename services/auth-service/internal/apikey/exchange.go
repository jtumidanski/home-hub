package apikey

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	authjwt "github.com/jtumidanski/home-hub/services/auth-service/internal/jwt"
	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/model"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

const (
	exchangePath    = "/internal/api-keys/exchange"
	maxExchangeBody = 1024
	// lastUsedInterval is how stale last_used_at must be before it is written.
	lastUsedInterval = time.Minute
)

// Reasons a key exchange is refused. They are logged and never sent.
const (
	reasonBodyTooLarge = "body_too_large"
	reasonInvalidBody  = "invalid_body"
	reasonMalformedKey = "malformed_key"
	reasonUnknownKey   = "unknown_key"
	reasonRevoked      = "revoked"
	reasonExpired      = "expired"
	reasonNotMember    = "not_member"
)

// ExchangeRequest is the plain JSON body of a key exchange.
type ExchangeRequest struct {
	Key string `json:"key"`
}

// ExchangeResponse is the plain JSON answer to a successful key exchange.
type ExchangeResponse struct {
	Token          string     `json:"token"`
	TokenExpiresAt time.Time  `json:"token_expires_at"`
	KeyID          uuid.UUID  `json:"key_id"`
	UserID         uuid.UUID  `json:"user_id"`
	TenantID       uuid.UUID  `json:"tenant_id"`
	HouseholdID    uuid.UUID  `json:"household_id"`
	AccessLevel    string     `json:"access_level"`
	KeyExpiresAt   *time.Time `json:"key_expires_at"`
}

// rejection is why a key was refused. The IDs are uuid.Nil until the key's row
// is known.
type rejection struct {
	reason string
	keyID  uuid.UUID
	userID uuid.UUID
}

func (r *rejection) Error() string { return "api key rejected: " + r.reason }

// Exchange turns a usable key into a short-lived agent token. A refused key
// yields a *rejection.
func (p *Processor) Exchange(issuer *authjwt.Issuer, raw string) (ExchangeResponse, error) {
	if !validFormat(raw) {
		return ExchangeResponse{}, &rejection{reason: reasonMalformedKey}
	}
	m, err := model.Map(Make)(getByHash(hashKey(raw))(p.db.WithContext(p.ctx)))()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ExchangeResponse{}, &rejection{reason: reasonUnknownKey}
	}
	if err != nil {
		return ExchangeResponse{}, err
	}

	reject := func(reason string) (ExchangeResponse, error) {
		return ExchangeResponse{}, &rejection{reason: reason, keyID: m.Id(), userID: m.UserId()}
	}
	now := time.Now().UTC()
	switch m.Status(now) {
	case StatusRevoked:
		return reject(reasonRevoked)
	case StatusExpired:
		return reject(reasonExpired)
	}

	access, err := p.mc.Check(p.ctx, m.UserId(), m.TenantId(), m.HouseholdId())
	if err != nil {
		return ExchangeResponse{}, fmt.Errorf("%w: %w", ErrMembershipUnavailable, err)
	}
	if !access.Allowed {
		return reject(reasonNotMember)
	}

	if err := touchLastUsed(p.db.WithContext(p.ctx), m.Id(), now, lastUsedInterval); err != nil {
		p.l.WithError(err).WithField("key_id", m.Id().String()).Warn("failed to update last_used_at")
	}

	token, expiresAt, err := issuer.IssueAgent(m.UserId(), m.TenantId(), m.HouseholdId(), m.Id(), m.AccessLevel())
	if err != nil {
		return ExchangeResponse{}, err
	}
	return ExchangeResponse{
		Token:          token,
		TokenExpiresAt: expiresAt,
		KeyID:          m.Id(),
		UserID:         m.UserId(),
		TenantID:       m.TenantId(),
		HouseholdID:    m.HouseholdId(),
		AccessLevel:    m.AccessLevel(),
		KeyExpiresAt:   utc(m.ExpiresAt()),
	}, nil
}

// InitializeInternalRoutes mounts the key exchange mcp-service calls. It guards
// its one route itself, so it must be mounted outside the public API.
func InitializeInternalRoutes(db *gorm.DB, iss *authjwt.Issuer, mc auth.MembershipChecker, token string) func(l logrus.FieldLogger, router *mux.Router) {
	return func(l logrus.FieldLogger, router *mux.Router) {
		router.Handle(exchangePath,
			auth.RequireInternalToken(token)(exchangeHandler(db, iss, mc, l)),
		).Methods(http.MethodPost)
	}
}

func exchangeHandler(db *gorm.DB, iss *authjwt.Issuer, mc auth.MembershipChecker, l logrus.FieldLogger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		input, rej := readExchangeRequest(w, r)
		if rej != nil {
			rejectKey(w, l, rej)
			return
		}

		res, err := NewProcessor(l, r.Context(), db, mc).Exchange(iss, input.Key)
		if errors.As(err, &rej) {
			rejectKey(w, l, rej)
			return
		}
		if errors.Is(err, ErrMembershipUnavailable) {
			l.WithError(err).Warn("membership check failed")
			server.WriteJSONAPIError(w, http.StatusServiceUnavailable, "membership_unavailable", "Service Unavailable", "", "")
			return
		}
		if err != nil {
			l.WithError(err).Error("API key exchange failed")
			server.WriteError(w, http.StatusInternalServerError, "Error", "")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err := json.NewEncoder(w).Encode(res); err != nil {
			l.WithError(err).Warn("failed to write key exchange response")
		}
	})
}

// readExchangeRequest reads at most maxExchangeBody bytes. The read and decode
// errors are dropped because they can quote the body.
func readExchangeRequest(w http.ResponseWriter, r *http.Request) (ExchangeRequest, *rejection) {
	var input ExchangeRequest
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxExchangeBody))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return input, &rejection{reason: reasonBodyTooLarge}
	}
	if err != nil || json.Unmarshal(body, &input) != nil {
		return input, &rejection{reason: reasonInvalidBody}
	}
	return input, nil
}

// rejectKey logs the reason and writes the one 401 every refused key shares.
func rejectKey(w http.ResponseWriter, l logrus.FieldLogger, rej *rejection) {
	fields := logrus.Fields{"reason": rej.reason}
	if rej.keyID != uuid.Nil {
		fields["key_id"] = rej.keyID.String()
		fields["user_id"] = rej.userID.String()
	}
	l.WithFields(fields).Warn("API key rejected")
	server.WriteError(w, http.StatusUnauthorized, "Unauthorized", "Invalid API key")
}
