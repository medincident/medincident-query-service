package employee

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/guregu/null/v6"
	"github.com/samber/oops"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	employeev1 "github.com/medincident/medincident-query-service/gen/medincident/event/employee/v1"
	"github.com/medincident/medincident-query-service/internal/model"
)

// ApplyVacationScheduled inserts a scheduled vacation row. The
// aggregate_id in the envelope is the employee_id; the vacation_id
// comes from the event payload.
func (p *Projector) ApplyVacationScheduled(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	seq uint64,
	ev *employeev1.VacationScheduled,
) error {
	empID, vacID, err := parseVacationIDs(aggregateID, ev.GetVacationId())
	if err != nil {
		return err
	}
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := model.EmployeeVacation{
			ID:            vacID,
			EmployeeID:    empID,
			State:         model.VacationStateScheduled,
			StartsAt:      ev.GetStartsAt().AsTime(),
			EndsAt:        nullTimeFromProto(ev.EndsAt),
			EventSequence: int64(seq), //nolint:gosec // JetStream stream sequence fits in int64
			CreatedAt:     occurredAt.UTC(),
			UpdatedAt:     occurredAt.UTC(),
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return oops.In("projector.employee.vacation").
				Code(ErrCodeVacationProjectionFailed).
				With("vacation_id", vacID).
				Wrap(err)
		}
		return refreshCardVacations(ctx, tx, empID, occurredAt.UTC())
	})
}

// ApplyVacationStarted transitions a scheduled vacation to active,
// or inserts a new active row if no prior scheduled one exists.
func (p *Projector) ApplyVacationStarted(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	seq uint64,
	ev *employeev1.VacationStarted,
) error {
	empID, vacID, err := parseVacationIDs(aggregateID, ev.GetVacationId())
	if err != nil {
		return err
	}
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := model.EmployeeVacation{
			ID:            vacID,
			EmployeeID:    empID,
			State:         model.VacationStateActive,
			StartsAt:      ev.GetStartsAt().AsTime(),
			EndsAt:        nullTimeFromProto(ev.EndsAt),
			EventSequence: int64(seq), //nolint:gosec // JetStream stream sequence fits in int64
			CreatedAt:     occurredAt.UTC(),
			UpdatedAt:     occurredAt.UTC(),
		}
		// Upsert: create if missing, transition if present. The WHERE
		// inside the OnConflict block gates the update on
		// event_sequence so redelivery is a no-op.
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"state":          row.State,
				"starts_at":      row.StartsAt,
				"event_sequence": row.EventSequence,
				"updated_at":     row.UpdatedAt,
			}),
			Where: clause.Where{Exprs: []clause.Expression{
				clause.Expr{
					SQL:  "employee_vacations.event_sequence < ?",
					Vars: []any{int64(seq)}, //nolint:gosec // JetStream stream sequence fits in int64
				},
			}},
		}).Create(&row).Error; err != nil {
			return oops.In("projector.employee.vacation").
				Code(ErrCodeVacationProjectionFailed).
				With("vacation_id", vacID).
				Wrap(err)
		}
		return refreshCardVacations(ctx, tx, empID, occurredAt.UTC())
	})
}

// ApplyVacationEndDateChanged updates the ends_at column on an
// existing vacation row. Sequence-guarded.
func (p *Projector) ApplyVacationEndDateChanged(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	seq uint64,
	ev *employeev1.VacationEndDateChanged,
) error {
	empID, vacID, err := parseVacationIDs(aggregateID, ev.GetVacationId())
	if err != nil {
		return err
	}
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.EmployeeVacation{}).
			Where("id = ? AND event_sequence < ?", vacID, int64(seq)). //nolint:gosec // JetStream stream sequence fits in int64
			Updates(map[string]any{
				"ends_at":        nullTimeFromProto(ev.EndsAt),
				"event_sequence": int64(seq), //nolint:gosec // JetStream stream sequence fits in int64
				"updated_at":     occurredAt.UTC(),
			})
		if res.Error != nil {
			return oops.In("projector.employee.vacation").
				Code(ErrCodeVacationProjectionFailed).
				With("vacation_id", vacID).
				Wrap(res.Error)
		}
		return refreshCardVacations(ctx, tx, empID, occurredAt.UTC())
	})
}

// ApplyVacationEnded marks the vacation as ended and stamps the
// final ends_at.
func (p *Projector) ApplyVacationEnded(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	seq uint64,
	ev *employeev1.VacationEnded,
) error {
	return p.applyVacationTerminal(ctx, aggregateID, occurredAt, seq,
		ev.GetVacationId(), model.VacationStateEnded, nullTimeFromProto(ev.EndsAt))
}

// ApplyVacationCancelled marks a vacation as cancelled.
func (p *Projector) ApplyVacationCancelled(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	seq uint64,
	ev *employeev1.VacationCancelled,
) error {
	return p.applyVacationTerminal(ctx, aggregateID, occurredAt, seq,
		ev.GetVacationId(), model.VacationStateCancelled, null.Time{})
}

// applyVacationTerminal is the shared implementation for Ended and
// Cancelled — both are final-state transitions with optional
// ends_at updates.
func (p *Projector) applyVacationTerminal(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	seq uint64,
	vacationID, finalState string,
	endsAt null.Time,
) error {
	empID, vacID, err := parseVacationIDs(aggregateID, vacationID)
	if err != nil {
		return err
	}
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{
			"state":          finalState,
			"event_sequence": int64(seq), //nolint:gosec // JetStream stream sequence fits in int64
			"updated_at":     occurredAt.UTC(),
		}
		if endsAt.Valid {
			updates["ends_at"] = endsAt
		}
		res := tx.Model(&model.EmployeeVacation{}).
			Where("id = ? AND event_sequence < ?", vacID, int64(seq)). //nolint:gosec // JetStream stream sequence fits in int64
			Updates(updates)
		if res.Error != nil {
			return oops.In("projector.employee.vacation").
				Code(ErrCodeVacationProjectionFailed).
				With("vacation_id", vacID).
				Wrap(res.Error)
		}
		return refreshCardVacations(ctx, tx, empID, occurredAt.UTC())
	})
}

// parseVacationIDs extracts the employee-id and vacation-id UUIDs
// from the envelope aggregate id and the event payload. The envelope
// aggregate id is the employee id; the vacation id comes from the
// event body.
func parseVacationIDs(aggregateID, vacationID string) (empID, vacID uuid.UUID, err error) {
	empID, err = uuid.Parse(aggregateID)
	if err != nil {
		return uuid.Nil, uuid.Nil, oops.In("projector.employee.vacation").
			Code(ErrCodeEmployeeAggregateIDInvalid).
			With("aggregate_id", aggregateID).
			Wrap(err)
	}
	vacID, err = uuid.Parse(vacationID)
	if err != nil {
		return uuid.Nil, uuid.Nil, oops.In("projector.employee.vacation").
			Code(ErrCodeVacationProjectionFailed).
			With("vacation_id", vacationID).
			Wrap(err)
	}
	return empID, vacID, nil
}

// nullTimeFromProto converts an optional *timestamppb.Timestamp to a
// guregu null.Time. A nil pointer (field unset) → null; any non-nil
// value is materialised as Valid, even for the Unix epoch, because
// the proto nil-vs-set distinction is the thing we want to preserve.
func nullTimeFromProto(p *timestamppb.Timestamp) null.Time {
	if p == nil {
		return null.Time{}
	}
	return null.TimeFrom(p.AsTime().UTC())
}

// refreshCardVacations re-reads the employee's current-active and
// next-scheduled vacation from employee_vacations and stamps the
// derived pointer columns on the card row. Called at the end of
// every vacation handler to sidestep incremental-maintenance races.
func refreshCardVacations(ctx context.Context, tx *gorm.DB, empID uuid.UUID, now time.Time) error {
	var active model.EmployeeVacation
	activeErr := tx.WithContext(ctx).
		Where("employee_id = ? AND state = ?", empID, model.VacationStateActive).
		Order("starts_at DESC").
		First(&active).Error

	var next model.EmployeeVacation
	nextErr := tx.WithContext(ctx).
		Where("employee_id = ? AND state = ? AND starts_at > ?", empID, model.VacationStateScheduled, now).
		Order("starts_at ASC").
		First(&next).Error

	var nilUUID *uuid.UUID
	var nilTime null.Time
	updates := map[string]any{
		"current_vacation_id":      nilUUID,
		"current_vacation_ends_at": nilTime,
		"next_vacation_id":         nilUUID,
		"next_vacation_starts_at":  nilTime,
		"updated_at":               now,
	}
	if activeErr == nil {
		activeID := active.ID
		updates["current_vacation_id"] = &activeID
		updates["current_vacation_ends_at"] = active.EndsAt
	} else if !errors.Is(activeErr, gorm.ErrRecordNotFound) {
		return oops.In("projector.employee.vacation").
			Code(ErrCodeVacationProjectionFailed).
			With("employee_id", empID).
			Wrap(activeErr)
	}
	if nextErr == nil {
		nextID := next.ID
		updates["next_vacation_id"] = &nextID
		updates["next_vacation_starts_at"] = null.TimeFrom(next.StartsAt)
	} else if !errors.Is(nextErr, gorm.ErrRecordNotFound) {
		return oops.In("projector.employee.vacation").
			Code(ErrCodeVacationProjectionFailed).
			With("employee_id", empID).
			Wrap(nextErr)
	}
	if err := tx.WithContext(ctx).Model(&model.EmployeeCard{}).
		Where("employee_id = ?", empID).
		Updates(updates).Error; err != nil {
		return oops.In("projector.employee.vacation").
			Code(ErrCodeVacationProjectionFailed).
			With("employee_id", empID).
			Wrap(err)
	}
	return nil
}
