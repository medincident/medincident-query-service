package consumer

import (
	"strconv"

	"github.com/nats-io/nats.go"
)

// HeaderMedincidentSeq is the NATS header carrying the per-aggregate
// monotonic sequence. The publisher service sets it to outbox.events.id
// (a BIGINT IDENTITY column). Handlers use the parsed value as an
// idempotency guard: any event whose sequence is <= the row's stored
// event_sequence is ignored as already-applied.
const HeaderMedincidentSeq = "Medincident-Seq"

// ParseMedincidentSeq reads the sequence header from the given NATS
// header set. Returns (sequence, true) on success, (0, false) if the
// header is missing or not a valid uint64. Callers treat the false
// return as "legacy message" and fall back to naive idempotency.
func ParseMedincidentSeq(h nats.Header) (uint64, bool) {
	raw := h.Get(HeaderMedincidentSeq)
	if raw == "" {
		return 0, false
	}
	seq, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return seq, true
}
