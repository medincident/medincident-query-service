//go:build integration

package integration_test

import (
	"testing"

	"github.com/nats-io/nats.go"
	"github.com/stretchr/testify/require"

	"github.com/medincident/medincident-query-service/internal/consumer"
)

func TestParseMedincidentSeqHeader(t *testing.T) {
	t.Run("valid header", func(t *testing.T) {
		hdr := nats.Header{}
		hdr.Set("Medincident-Seq", "42")
		seq, ok := consumer.ParseMedincidentSeq(hdr)
		require.True(t, ok)
		require.Equal(t, uint64(42), seq)
	})
	t.Run("missing header returns zero", func(t *testing.T) {
		seq, ok := consumer.ParseMedincidentSeq(nats.Header{})
		require.False(t, ok)
		require.Equal(t, uint64(0), seq)
	})
	t.Run("malformed header returns zero", func(t *testing.T) {
		hdr := nats.Header{}
		hdr.Set("Medincident-Seq", "not-a-number")
		seq, ok := consumer.ParseMedincidentSeq(hdr)
		require.False(t, ok)
		require.Equal(t, uint64(0), seq)
	})
}
