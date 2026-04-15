package employee

import "testing"

func TestShouldApply(t *testing.T) {
	cases := []struct {
		name     string
		stored   int64
		incoming uint64
		want     bool
	}{
		{"fresh insert", 0, 5, true},
		{"redelivery equal", 5, 5, false},
		{"newer event", 5, 6, true},
		{"stale out-of-order", 10, 5, false},
		{"legacy incoming", 5, 0, true},
		{"legacy on fresh row", 0, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldApply(tc.stored, tc.incoming); got != tc.want {
				t.Fatalf("shouldApply(%d, %d) = %v, want %v",
					tc.stored, tc.incoming, got, tc.want)
			}
		})
	}
}
