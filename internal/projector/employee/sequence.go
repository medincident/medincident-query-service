package employee

// shouldApply decides whether a handler should actually apply an event
// based on the row's currently-stored event_sequence and the incoming
// event's sequence.
//
// Rules:
//   - legacy events (incoming seq == 0): always apply with naive
//     idempotency (caller's responsibility). shouldApply returns true.
//   - non-legacy: apply iff incoming > stored. Equal or less means
//     redelivery or an older out-of-order event; skip.
func shouldApply(storedSequence int64, incoming uint64) bool {
	if incoming == 0 {
		return true
	}
	return incoming > uint64(storedSequence) //nolint:gosec // event_sequence is always a non-negative JetStream seq
}
