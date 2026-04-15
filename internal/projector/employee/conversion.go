package employee

import "github.com/guregu/null/v6"

// nullStringFromProtoPtr converts an optional proto string field to a
// guregu null.String. Mirrors the same helper in the orgstructure
// projector but is package-private to employee so the two packages
// stay independently compilable.
func nullStringFromProtoPtr(p *string) null.String {
	if p == nil {
		return null.String{}
	}
	return null.StringFrom(*p)
}
