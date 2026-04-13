package identity

import (
	"context"
	"time"

	"github.com/guregu/null/v6"
	"github.com/samber/oops"
	"gorm.io/gorm/clause"

	usersv1 "github.com/medincident/medincident-query-service/gen/zitadel/users/v1"
	"github.com/medincident/medincident-query-service/internal/model"
)

// Error codes emitted by the User projector methods.
const (
	ErrCodeUserAggregateIDEmpty = "user_aggregate_id_empty"
	ErrCodeUserProjectionFailed = "user_projection_failed"
)

// ApplyUserHumanAdded upserts a user projection. DoNothing on conflict
// preserves any subsequent updates that may have arrived earlier under
// out-of-order delivery.
func (p *Projector) ApplyUserHumanAdded(
	ctx context.Context,
	userID string,
	occurredAt time.Time,
	event *usersv1.UserHumanAdded,
) error {
	if userID == "" {
		return oops.In("projector.identity.user").
			Code(ErrCodeUserAggregateIDEmpty).
			Errorf("user aggregate id empty")
	}

	row := model.User{
		ID:                userID,
		UserName:          event.GetUserName(),
		FirstName:         event.GetFirstName(),
		LastName:          event.GetLastName(),
		DisplayName:       event.GetDisplayName(),
		NickName:          nullStringFromProto(event.NickName),
		Email:             event.GetEmail(),
		EmailVerified:     false,
		PreferredLanguage: event.GetPreferredLanguage(),
		Gender:            int32(event.GetGender()),
		CreatedAt:         occurredAt.UTC(),
		UpdatedAt:         occurredAt.UTC(),
	}

	res := p.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&row)
	if res.Error != nil {
		return oops.In("projector.identity.user").
			Code(ErrCodeUserProjectionFailed).
			With("user_id", userID).
			Wrap(res.Error)
	}
	return nil
}

// ApplyUserHumanProfileChanged applies a partial update driven by the
// FieldMask carried in the event. Paths not listed in the mask are
// left untouched. Optional fields (nick_name) are explicitly cleared
// when the path is present and the value is unset.
func (p *Projector) ApplyUserHumanProfileChanged(
	ctx context.Context,
	userID string,
	occurredAt time.Time,
	event *usersv1.UserHumanProfileChanged,
) error {
	if userID == "" {
		return oops.In("projector.identity.user").
			Code(ErrCodeUserAggregateIDEmpty).
			Errorf("user aggregate id empty")
	}
	mask := event.GetUpdatedFields()
	if mask == nil || len(mask.GetPaths()) == 0 {
		return nil
	}

	updates := map[string]any{"updated_at": occurredAt.UTC()}
	for _, path := range mask.GetPaths() {
		switch path {
		case "first_name":
			updates["first_name"] = event.GetFirstName()
		case "last_name":
			updates["last_name"] = event.GetLastName()
		case "display_name":
			updates["display_name"] = event.GetDisplayName()
		case "preferred_language":
			updates["preferred_language"] = event.GetPreferredLanguage()
		case "gender":
			updates["gender"] = int32(event.GetGender())
		case "nick_name":
			updates["nick_name"] = nullStringFromProto(event.NickName)
		}
	}
	if len(updates) == 1 {
		// Only updated_at would change — nothing interesting happened.
		return nil
	}

	res := p.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", userID).
		Updates(updates)
	if res.Error != nil {
		return oops.In("projector.identity.user").
			Code(ErrCodeUserProjectionFailed).
			With("user_id", userID).
			Wrap(res.Error)
	}
	if res.RowsAffected == 0 {
		p.logger.Debug().
			Str("user_id", userID).
			Msg("user profile_changed before added; skipped")
	}
	return nil
}

// ApplyUserHumanEmailChanged rewrites the email column and resets
// email_verified to false. Zitadel's own model treats a fresh address
// as unverified until a subsequent UserHumanEmailVerified arrives.
func (p *Projector) ApplyUserHumanEmailChanged(
	ctx context.Context,
	userID string,
	occurredAt time.Time,
	event *usersv1.UserHumanEmailChanged,
) error {
	if userID == "" {
		return oops.In("projector.identity.user").
			Code(ErrCodeUserAggregateIDEmpty).
			Errorf("user aggregate id empty")
	}
	res := p.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", userID).
		Updates(map[string]any{
			"email":          event.GetEmail(),
			"email_verified": false,
			"updated_at":     occurredAt.UTC(),
		})
	if res.Error != nil {
		return oops.In("projector.identity.user").
			Code(ErrCodeUserProjectionFailed).
			With("user_id", userID).
			Wrap(res.Error)
	}
	if res.RowsAffected == 0 {
		p.logger.Debug().
			Str("user_id", userID).
			Msg("user email_changed before added; skipped")
	}
	return nil
}

// ApplyUserHumanEmailVerified flips email_verified to true. The proto
// payload is empty (marker event); only userID and occurredAt are
// consulted.
func (p *Projector) ApplyUserHumanEmailVerified(
	ctx context.Context,
	userID string,
	occurredAt time.Time,
) error {
	if userID == "" {
		return oops.In("projector.identity.user").
			Code(ErrCodeUserAggregateIDEmpty).
			Errorf("user aggregate id empty")
	}
	res := p.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", userID).
		Updates(map[string]any{
			"email_verified": true,
			"updated_at":     occurredAt.UTC(),
		})
	if res.Error != nil {
		return oops.In("projector.identity.user").
			Code(ErrCodeUserProjectionFailed).
			With("user_id", userID).
			Wrap(res.Error)
	}
	if res.RowsAffected == 0 {
		p.logger.Debug().
			Str("user_id", userID).
			Msg("user email_verified before added; skipped")
	}
	return nil
}

// nullStringFromProto converts a proto optional string to a
// null.String. A nil pointer becomes an Invalid null.String.
func nullStringFromProto(v *string) null.String {
	if v == nil {
		return null.String{}
	}
	return null.StringFrom(*v)
}
