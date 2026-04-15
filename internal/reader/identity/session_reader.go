package identity

import (
	"context"
	"errors"

	"github.com/samber/oops"
	"gorm.io/gorm"

	"github.com/medincident/medincident-query-service/internal/model"
)

// Error codes emitted by SessionReader methods.
const (
	ErrCodeSessionNotFound    = "session_not_found"
	ErrCodeSessionLoadFailed  = "session_load_failed"
	ErrCodeSessionCountFailed = "session_count_failed"
)

// Get returns the Session projection row for the given Zitadel session id.
func (r *SessionReader) Get(
	ctx context.Context,
	sessionID string,
) (*model.Session, error) {
	var row model.Session
	if err := r.db.WithContext(ctx).First(&row, "id = ?", sessionID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, oops.In("reader.identity.session").
				Code(ErrCodeSessionNotFound).
				Public("Session not found.").
				With("session_id", sessionID).
				Errorf("not found")
		}
		return nil, oops.In("reader.identity.session").
			Code(ErrCodeSessionLoadFailed).
			With("session_id", sessionID).
			Wrap(err)
	}
	return &row, nil
}

// List returns up to query.Limit sessions ordered by created_at DESC.
func (r *SessionReader) List(
	ctx context.Context,
	query ListQuery,
) ([]*model.Session, error) {
	if err := query.normalize(); err != nil {
		return nil, err
	}
	var rows []*model.Session
	err := r.db.WithContext(ctx).
		Order("created_at DESC, id DESC").
		Limit(query.Limit).
		Offset(query.Offset).
		Find(&rows).Error
	if err != nil {
		return nil, oops.In("reader.identity.session").
			Code(ErrCodeSessionLoadFailed).
			Wrap(err)
	}
	return rows, nil
}

// ListByUser returns sessions that have been linked to the given
// Zitadel user id via a SessionUserChecked event. Sessions without a
// user check are omitted.
func (r *SessionReader) ListByUser(
	ctx context.Context,
	userID string,
	query ListQuery,
) ([]*model.Session, error) {
	if err := query.normalize(); err != nil {
		return nil, err
	}
	var rows []*model.Session
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC, id DESC").
		Limit(query.Limit).
		Offset(query.Offset).
		Find(&rows).Error
	if err != nil {
		return nil, oops.In("reader.identity.session").
			Code(ErrCodeSessionLoadFailed).
			With("user_id", userID).
			Wrap(err)
	}
	return rows, nil
}

// Count returns the total number of projected sessions.
func (r *SessionReader) Count(ctx context.Context) (int64, error) {
	var total int64
	if err := r.db.WithContext(ctx).
		Model(&model.Session{}).
		Count(&total).Error; err != nil {
		return 0, oops.In("reader.identity.session").
			Code(ErrCodeSessionCountFailed).
			Wrap(err)
	}
	return total, nil
}
