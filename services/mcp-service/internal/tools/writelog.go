package tools

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
	"github.com/jtumidanski/home-hub/shared/go/logging"
)

// logWrite records one call of a write tool. outcome is ok, error or partial.
// Only the IDs in t are logged, never other content. extra, which may be nil,
// holds the counts of a tool that makes several writes.
func logWrite(ctx context.Context, d Deps, def Def, t Targets, outcome string, extra logrus.Fields, dur time.Duration) {
	requestID, _ := logging.FieldsFromContext(ctx)["request_id"].(string)
	principal, _ := authn.FromContext(ctx)
	d.Log.WithFields(extra).WithFields(logrus.Fields{
		"request_id":   requestID,
		"key_id":       principal.KeyID.String(),
		"user_id":      principal.UserID.String(),
		"tenant_id":    principal.TenantID.String(),
		"household_id": principal.HouseholdID.String(),
		"tool":         def.Name,
		"targets":      onlyIDs(t),
		"outcome":      outcome,
		"duration_ms":  dur.Milliseconds(),
	}).Info("mcp_write")
}

// targetsOf runs targets, which reads arguments and results that nothing has
// checked. A panic in it loses the targets and nothing else. The panic value is
// not logged, because it can hold stored content.
func targetsOf[In any](d Deps, tool, requestID string, targets func(In, any) Targets, in In, out any) (t Targets) {
	if targets == nil {
		return nil
	}
	defer func() {
		if r := recover(); r != nil {
			d.Log.WithFields(logrus.Fields{
				"tool": tool, "request_id": requestID, "panic_type": fmt.Sprintf("%T", r),
			}).Error("tool targets panicked")
			t = nil
		}
	}()
	return targets(in, out)
}

// onlyIDs returns the entries of t that are canonical IDs or lists holding
// them. Everything else is dropped, so that an argument cannot reach the log.
func onlyIDs(t Targets) Targets {
	out := Targets{}
	for name, value := range t {
		switch value := value.(type) {
		case string:
			if isID(value) {
				out[name] = value
			}
		case []string:
			var kept []string
			for _, element := range value {
				if isID(element) {
					kept = append(kept, element)
				}
			}
			if kept != nil {
				out[name] = kept
			}
		}
	}
	return out
}

func isID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id.String() == value
}

// canonicalID returns value in the form logWrite keeps. A value that is not an
// ID is returned unchanged, for logWrite to drop.
func canonicalID(value string) string {
	if id, err := uuid.Parse(value); err == nil {
		return id.String()
	}
	return value
}

// createdID is the ID of the resource a create tool answered with, or "".
func createdID(out any) string {
	object, _ := out.(map[string]any)
	id, _ := object["id"].(string)
	return canonicalID(id)
}
