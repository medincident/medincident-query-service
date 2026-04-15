// Package drift contains the periodic invariant check that recomputes
// every projection counter from base tables and reports any rows that
// disagree. The detector is the second line of defence: handler bugs
// that silently under- or over-count fail the CHECK (>= 0) constraint
// at commit time, but *arithmetic* drift (e.g. wrong sign on a delta)
// can only be caught by recomputation.
package drift

import (
	"context"

	"github.com/rs/zerolog"
	"github.com/samber/oops"
	"gorm.io/gorm"
)

// ErrCodeDriftQueryFailed is returned if a drift invariant query
// fails. A non-nil error from Run means the detector itself broke,
// not that drift was found — that's the slice return value.
const ErrCodeDriftQueryFailed = "drift_query_failed"

// Report describes a single invariant failure found by Run.
type Report struct {
	Invariant string `gorm:"column:invariant"`
	ScopeID   string `gorm:"column:scope_id"`
	Counter   int64  `gorm:"column:counter"`
	Truth     int64  `gorm:"column:truth"`
}

// Detector runs the invariant query set.
type Detector struct {
	db     *gorm.DB
	logger *zerolog.Logger
}

// NewDetector constructs a Detector.
func NewDetector(db *gorm.DB, logger *zerolog.Logger) *Detector {
	return &Detector{db: db, logger: logger}
}

// Run executes every invariant query and returns the set of failures.
// An empty slice + nil error means no drift was found. The detector
// logs at error level when drift is reported so operators see it in
// production even if the caller discards the result.
func (d *Detector) Run(ctx context.Context) ([]Report, error) {
	var out []Report

	queries := []struct {
		name string
		sql  string
	}{
		{
			name: "organization_counters.employees_total",
			sql: `
SELECT 'organization_counters.employees_total' AS invariant,
       oc.organization_id::text                AS scope_id,
       oc.employees_total                      AS counter,
       COALESCE((SELECT COUNT(*) FROM projections.employees e
                  WHERE e.organization_id = oc.organization_id
                    AND e.terminated_at IS NULL), 0) AS truth
  FROM projections.organization_counters oc
 WHERE oc.employees_total <> COALESCE(
       (SELECT COUNT(*) FROM projections.employees e
         WHERE e.organization_id = oc.organization_id
           AND e.terminated_at IS NULL), 0)`,
		},
		{
			name: "clinic_counters.employees_total",
			sql: `
SELECT 'clinic_counters.employees_total' AS invariant,
       cc.clinic_id::text                 AS scope_id,
       cc.employees_total                 AS counter,
       COALESCE((SELECT COUNT(*) FROM projections.employees e
                  WHERE e.clinic_id = cc.clinic_id
                    AND e.terminated_at IS NULL), 0) AS truth
  FROM projections.clinic_counters cc
 WHERE cc.employees_total <> COALESCE(
       (SELECT COUNT(*) FROM projections.employees e
         WHERE e.clinic_id = cc.clinic_id
           AND e.terminated_at IS NULL), 0)`,
		},
		{
			name: "department_counters.employees_total",
			sql: `
SELECT 'department_counters.employees_total' AS invariant,
       dc.department_id::text                AS scope_id,
       dc.employees_total                    AS counter,
       COALESCE((SELECT COUNT(*) FROM projections.employees e
                  WHERE e.department_id = dc.department_id
                    AND e.terminated_at IS NULL), 0) AS truth
  FROM projections.department_counters dc
 WHERE dc.employees_total <> COALESCE(
       (SELECT COUNT(*) FROM projections.employees e
         WHERE e.department_id = dc.department_id
           AND e.terminated_at IS NULL), 0)`,
		},
		{
			name: "orphan_employee_vacation",
			sql: `
SELECT 'orphan_employee_vacation' AS invariant,
       v.id::text                 AS scope_id,
       0                          AS counter,
       0                          AS truth
  FROM projections.employee_vacations v
 WHERE NOT EXISTS (SELECT 1 FROM projections.employees e WHERE e.id = v.employee_id)`,
		},
	}

	for _, q := range queries {
		var rows []Report
		if err := d.db.WithContext(ctx).Raw(q.sql).Scan(&rows).Error; err != nil {
			return nil, oops.In("drift").
				Code(ErrCodeDriftQueryFailed).
				With("invariant", q.name).
				Wrap(err)
		}
		out = append(out, rows...)
	}

	if len(out) > 0 {
		d.logger.Error().Int("reports", len(out)).Msg("drift detected")
	}
	return out, nil
}
