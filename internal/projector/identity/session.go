package identity

import (
	"context"
	"encoding/json"
	"time"

	"github.com/guregu/null/v6"
	"github.com/samber/oops"
	"gorm.io/datatypes"
	"gorm.io/gorm/clause"

	sessionsv1 "github.com/medincident/medincident-query-service/gen/zitadel/sessions/v1"
	"github.com/medincident/medincident-query-service/internal/model"
)

// Error codes emitted by the Session projector methods.
const (
	ErrCodeSessionAggregateIDEmpty   = "session_aggregate_id_empty"
	ErrCodeSessionUserAgentEncodeErr = "session_user_agent_encode_failed"
	ErrCodeSessionProjectionFailed   = "session_projection_failed"
)

// emptyJSONBytes is the canonical empty object for a JSONB column.
// Stored when the session has no user_agent attached.
var emptyJSONBytes = []byte(`{}`)

// userAgentJSON is the on-disk shape of a zitadel.sessions.v1.UserAgent
// value. We transcode the proto message into a plain map before
// writing so the storage format is independent of protojson quirks
// and survives future proto additions without a DB migration.
type userAgentJSON struct {
	IP            string              `json:"ip"`
	Headers       map[string][]string `json:"headers,omitempty"`
	FingerprintID *string             `json:"fingerprint_id,omitempty"`
	Description   *string             `json:"description,omitempty"`
}

// ApplySessionAdded upserts a fresh session row. user_agent is stored
// as JSONB; a nil UserAgent becomes `{}`.
func (p *Projector) ApplySessionAdded(
	ctx context.Context,
	sessionID string,
	occurredAt time.Time,
	event *sessionsv1.SessionAdded,
) error {
	if sessionID == "" {
		return oops.In("projector.identity.session").
			Code(ErrCodeSessionAggregateIDEmpty).
			Errorf("session aggregate id empty")
	}

	agent, err := encodeUserAgent(event.GetUserAgent())
	if err != nil {
		return oops.In("projector.identity.session").
			Code(ErrCodeSessionUserAgentEncodeErr).
			With("session_id", sessionID).
			Wrap(err)
	}

	row := model.Session{
		ID:        sessionID,
		UserAgent: agent,
		CreatedAt: occurredAt.UTC(),
		UpdatedAt: occurredAt.UTC(),
	}

	res := p.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&row)
	if res.Error != nil {
		return oops.In("projector.identity.session").
			Code(ErrCodeSessionProjectionFailed).
			With("session_id", sessionID).
			Wrap(res.Error)
	}
	return nil
}

// ApplySessionUserChecked updates the session row with the most recent
// user check. No-op if the row is absent (out-of-order delivery).
func (p *Projector) ApplySessionUserChecked(
	ctx context.Context,
	sessionID string,
	occurredAt time.Time,
	event *sessionsv1.SessionUserChecked,
) error {
	if sessionID == "" {
		return oops.In("projector.identity.session").
			Code(ErrCodeSessionAggregateIDEmpty).
			Errorf("session aggregate id empty")
	}

	updates := map[string]any{
		"user_id":             null.StringFrom(event.GetUserId()),
		"user_resource_owner": null.StringFrom(event.GetUserResourceOwner()),
		"preferred_language":  nullStringFromProto(event.PreferredLanguage),
		"updated_at":          occurredAt.UTC(),
	}
	if ts := event.GetCheckedAt(); ts != nil {
		updates["checked_at"] = null.TimeFrom(ts.AsTime())
	}

	res := p.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ?", sessionID).
		Updates(updates)
	if res.Error != nil {
		return oops.In("projector.identity.session").
			Code(ErrCodeSessionProjectionFailed).
			With("session_id", sessionID).
			Wrap(res.Error)
	}
	if res.RowsAffected == 0 {
		p.logger.Debug().
			Str("session_id", sessionID).
			Msg("session user_checked before added; skipped")
	}
	return nil
}

// encodeUserAgent marshals a proto UserAgent into the on-disk JSON
// format used by projections.sessions.user_agent.
func encodeUserAgent(ua *sessionsv1.UserAgent) (datatypes.JSON, error) {
	if ua == nil {
		return datatypes.JSON(emptyJSONBytes), nil
	}
	wire := userAgentJSON{
		IP:            ua.GetIp(),
		FingerprintID: ua.FingerprintId,
		Description:   ua.Description,
	}
	if headers := ua.GetHeaders(); len(headers) > 0 {
		wire.Headers = make(map[string][]string, len(headers))
		for name, values := range headers {
			wire.Headers[name] = append([]string(nil), values.GetValues()...)
		}
	}
	buf, err := json.Marshal(wire)
	if err != nil {
		return nil, err
	}
	return datatypes.JSON(buf), nil
}
