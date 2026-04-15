package identity

import (
	"context"
	"errors"

	"github.com/samber/oops"
	"gorm.io/gorm"

	"github.com/medincident/medincident-query-service/internal/model"
)

// Error codes emitted by UserReader methods.
const (
	ErrCodeUserNotFound    = "user_not_found"
	ErrCodeUserLoadFailed  = "user_load_failed"
	ErrCodeUserCountFailed = "user_count_failed"
)

// Get returns the User projection row for the given Zitadel user id.
func (r *UserReader) Get(
	ctx context.Context,
	userID string,
) (*model.User, error) {
	var row model.User
	if err := r.db.WithContext(ctx).First(&row, "id = ?", userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, oops.In("reader.identity.user").
				Code(ErrCodeUserNotFound).
				Public("User not found.").
				With("user_id", userID).
				Errorf("not found")
		}
		return nil, oops.In("reader.identity.user").
			Code(ErrCodeUserLoadFailed).
			With("user_id", userID).
			Wrap(err)
	}
	return &row, nil
}

// GetByEmail returns the first User projection row that matches the
// given email address. Email is not guaranteed unique on the wire, so
// "first" is ordered deterministically by id.
func (r *UserReader) GetByEmail(
	ctx context.Context,
	email string,
) (*model.User, error) {
	var row model.User
	err := r.db.WithContext(ctx).
		Where("email = ?", email).
		Order("id ASC").
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, oops.In("reader.identity.user").
				Code(ErrCodeUserNotFound).
				Public("User not found.").
				With("email", email).
				Errorf("not found")
		}
		return nil, oops.In("reader.identity.user").
			Code(ErrCodeUserLoadFailed).
			With("email", email).
			Wrap(err)
	}
	return &row, nil
}

// List returns up to query.Limit users ordered by created_at DESC.
func (r *UserReader) List(
	ctx context.Context,
	query ListQuery,
) ([]*model.User, error) {
	if err := query.normalize(); err != nil {
		return nil, err
	}
	var rows []*model.User
	err := r.db.WithContext(ctx).
		Order("created_at DESC, id DESC").
		Limit(query.Limit).
		Offset(query.Offset).
		Find(&rows).Error
	if err != nil {
		return nil, oops.In("reader.identity.user").
			Code(ErrCodeUserLoadFailed).
			Wrap(err)
	}
	return rows, nil
}

// Count returns the total number of projected users.
func (r *UserReader) Count(ctx context.Context) (int64, error) {
	var total int64
	if err := r.db.WithContext(ctx).
		Model(&model.User{}).
		Count(&total).Error; err != nil {
		return 0, oops.In("reader.identity.user").
			Code(ErrCodeUserCountFailed).
			Wrap(err)
	}
	return total, nil
}
