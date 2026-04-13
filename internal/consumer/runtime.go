package consumer

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/rs/zerolog"
	"github.com/samber/oops"

	"github.com/medincident/medincident-query-service/internal/config"
)

// Stream identifiers created by operators and consumed by this service.
const (
	StreamNameMedincident = "medincident"
	StreamNameZitadel     = "zitadel"

	streamSubjectMedincident = "medincident.event.>"
	streamSubjectZitadel     = "zitadel.>"
)

// Error codes emitted by the consumer runtime.
const (
	ErrCodeStreamLookupFailed   = "stream_lookup_failed"
	ErrCodeConsumerCreateFailed = "consumer_create_failed"
	ErrCodeConsumeStartFailed   = "consume_start_failed"
)

// dispatchFn is the shared signature for HandleMedincident /
// HandleZitadel. Taking it as a parameter lets us build one generic
// stream worker instead of duplicating the runtime loop per stream.
type dispatchFn func(ctx context.Context, wire []byte) error

// Runtime owns the lifecycle of every JetStream consumer this service
// subscribes to. Start spins up one worker per stream; Shutdown stops
// them all in parallel and waits for in-flight messages to finish.
type Runtime struct {
	js      jetstream.JetStream
	cfg     *config.Config
	handler *Handler
	logger  *zerolog.Logger

	mu      sync.Mutex
	started bool
	stopped bool
	workers []*worker
}

// NewRuntime builds a Runtime. Start must be called to actually
// subscribe.
func NewRuntime(
	js jetstream.JetStream,
	cfg *config.Config,
	handler *Handler,
	logger *zerolog.Logger,
) *Runtime {
	return &Runtime{
		js:      js,
		cfg:     cfg,
		handler: handler,
		logger:  logger,
	}
}

// Start creates durable JetStream consumers on both the medincident
// and zitadel streams and begins consuming messages in the background.
// Returns the first error encountered while wiring any stream; on
// error, any worker already started is stopped before returning.
func (r *Runtime) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started {
		return nil
	}

	specs := []streamSpec{
		{
			streamName: StreamNameMedincident,
			subject:    streamSubjectMedincident,
			dispatch:   r.handler.HandleMedincident,
		},
		{
			streamName: StreamNameZitadel,
			subject:    streamSubjectZitadel,
			dispatch:   r.handler.HandleZitadel,
		},
	}

	for _, spec := range specs {
		w, err := r.startWorker(ctx, spec)
		if err != nil {
			r.stopAllLocked()
			return err
		}
		r.workers = append(r.workers, w)
	}
	r.started = true
	r.logger.Info().Msg("consumer runtime started")
	return nil
}

// Shutdown implements the samber/do Shutdowner protocol. It stops all
// workers, draining in-flight messages until ctx expires.
func (r *Runtime) Shutdown(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.started || r.stopped {
		return nil
	}
	r.stopAllLocked()
	r.stopped = true

	// Wait for workers to finish in-flight processing or ctx timeout.
	done := make(chan struct{})
	go func() {
		for _, w := range r.workers {
			w.wait()
		}
		close(done)
	}()
	select {
	case <-done:
		r.logger.Info().Msg("consumer runtime stopped")
		return nil
	case <-ctx.Done():
		r.logger.Warn().Msg("consumer runtime shutdown timeout")
		return ctx.Err()
	}
}

func (r *Runtime) stopAllLocked() {
	for _, w := range r.workers {
		w.stop()
	}
}

type streamSpec struct {
	streamName string
	subject    string
	dispatch   dispatchFn
}

func (r *Runtime) startWorker(ctx context.Context, spec streamSpec) (*worker, error) {
	stream, err := r.js.Stream(ctx, spec.streamName)
	if err != nil {
		return nil, oops.In("consumer.runtime").
			Code(ErrCodeStreamLookupFailed).
			With("stream", spec.streamName).
			Wrap(err)
	}

	durableName := r.cfg.Consumer.Name + "-" + spec.streamName
	cons, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:           durableName,
		Name:              durableName,
		AckPolicy:         jetstream.AckExplicitPolicy,
		AckWait:           consumerAckWait(r.cfg.Consumer.NakDelay),
		DeliverPolicy:     jetstream.DeliverAllPolicy,
		MaxDeliver:        r.cfg.Consumer.MaxDeliver,
		FilterSubject:     spec.subject,
		MaxAckPending:     r.cfg.Consumer.BatchSize,
		InactiveThreshold: 24 * time.Hour,
	})
	if err != nil {
		return nil, oops.In("consumer.runtime").
			Code(ErrCodeConsumerCreateFailed).
			With("stream", spec.streamName).
			With("durable", durableName).
			Wrap(err)
	}

	w := newWorker(spec, cons, r.cfg.Consumer.NakDelay, r.logger)
	if err := w.start(); err != nil {
		return nil, oops.In("consumer.runtime").
			Code(ErrCodeConsumeStartFailed).
			With("stream", spec.streamName).
			With("durable", durableName).
			Wrap(err)
	}
	r.logger.Info().
		Str("stream", spec.streamName).
		Str("durable", durableName).
		Msg("consumer started")
	return w, nil
}

// consumerAckWait gives the projector a little more time than the
// nak delay so a message is not redelivered while the previous Nak
// is still inflight on the server side.
func consumerAckWait(nakDelay time.Duration) time.Duration {
	minAckWait := 30 * time.Second
	if nakDelay*2 > minAckWait {
		return nakDelay * 2
	}
	return minAckWait
}

// worker is a single JetStream Consume loop. It owns the goroutine
// lifecycle for one stream and acks messages based on the dispatch
// function's return value.
type worker struct {
	spec     streamSpec
	cons     jetstream.Consumer
	nakDelay time.Duration
	logger   *zerolog.Logger

	ctx      context.Context
	cancel   context.CancelFunc
	consume  jetstream.ConsumeContext
	inflight sync.WaitGroup
}

func newWorker(spec streamSpec, cons jetstream.Consumer, nakDelay time.Duration, logger *zerolog.Logger) *worker {
	return &worker{
		spec:     spec,
		cons:     cons,
		nakDelay: nakDelay,
		logger:   logger,
	}
}

func (w *worker) start() error {
	w.ctx, w.cancel = context.WithCancel(context.Background())
	cc, err := w.cons.Consume(w.handleMsg)
	if err != nil {
		w.cancel()
		return err
	}
	w.consume = cc
	return nil
}

func (w *worker) stop() {
	if w.consume != nil {
		w.consume.Stop()
	}
	if w.cancel != nil {
		w.cancel()
	}
}

func (w *worker) wait() {
	w.inflight.Wait()
}

func (w *worker) handleMsg(msg jetstream.Msg) {
	w.inflight.Add(1)
	defer w.inflight.Done()

	// Re-derive a cancellable context per message so shutdown can
	// propagate through to the dispatch handler.
	ctx, cancel := context.WithCancel(w.ctx)
	defer cancel()

	err := w.spec.dispatch(ctx, msg.Data())
	if err == nil {
		if ackErr := msg.Ack(); ackErr != nil {
			w.logger.Warn().Err(ackErr).Str("stream", w.spec.streamName).Msg("ack failed")
		}
		return
	}

	// Context cancellation during shutdown: don't ack, let the
	// message redeliver on the next boot.
	if errors.Is(err, context.Canceled) {
		return
	}

	w.logger.Error().
		Err(err).
		Str("stream", w.spec.streamName).
		Str("subject", msg.Subject()).
		Msg("dispatch failed; nak with delay")
	if nakErr := msg.NakWithDelay(w.nakDelay); nakErr != nil {
		w.logger.Warn().Err(nakErr).Str("stream", w.spec.streamName).Msg("nak failed")
	}
}
