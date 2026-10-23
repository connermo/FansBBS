package logx

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// Sink stores what the recorder collects.
type Sink interface {
	// Prepare makes ready to store entries of the coming days, and lets go
	// of those kept long enough. It is called at start and every hour.
	Prepare(ctx context.Context, now time.Time) error
	WriteEvents(ctx context.Context, events []Event) error
	WriteRequests(ctx context.Context, requests []*Request) error
	// AddMinutes adds the counts to those already stored for each minute.
	AddMinutes(ctx context.Context, minutes []Minute) error
}

// LatencyBounds are the upper bounds, in milliseconds, of the buckets
// requests are counted in by how long they took; the last bucket has none.
var LatencyBounds = []int{25, 50, 100, 250, 500, 1000, 2500, 5000}

// Minute counts the requests to one route with one class of status in one
// minute. Every request is counted, those not kept one by one too.
type Minute struct {
	Minute      time.Time
	Method      string
	Route       string
	StatusClass int // 2 for 2xx, and so on
	Count       int
	DurationSum int64
	DurationMax int
	// Buckets counts requests by LatencyBounds, one more for the slowest.
	Buckets []int
}

type minuteKey struct {
	minute      int64
	method      string
	route       string
	statusClass int
}

// Recorder collects events and requests and stores them in batches, so that
// logging never waits on the database. When it falls behind it drops
// entries and says how many.
type Recorder struct {
	sink     Sink
	out      io.Writer
	outMu    sync.Mutex
	events   chan Event
	requests chan *Request
	flushes  chan chan struct{}

	droppedEvents   atomic.Int64
	droppedRequests atomic.Int64

	mu      sync.Mutex
	minutes map[minuteKey]*Minute

	done chan struct{}
}

const (
	queueSize  = 8192
	batchSize  = 500
	flushEvery = time.Second
)

// NewRecorder starts a recorder storing into sink until ctx ends. Every
// entry is also written to out as a JSON line, unless out is nil.
func NewRecorder(ctx context.Context, sink Sink, out io.Writer) *Recorder {
	r := &Recorder{
		sink: sink, out: out,
		events: make(chan Event, queueSize), requests: make(chan *Request, queueSize),
		flushes: make(chan chan struct{}), minutes: map[minuteKey]*Minute{}, done: make(chan struct{}),
	}
	go r.run(ctx)
	return r
}

// Emit records e, completed from ctx and the catalog.
func (r *Recorder) Emit(ctx context.Context, e Event) {
	e = complete(ctx, e)
	writeLine(r.out, &r.outMu, "event", e)
	r.enqueue(e)
}

// fromLog records an event made from a record of the standard log, which
// has written it out already.
func (r *Recorder) fromLog(ctx context.Context, e Event) {
	r.enqueue(complete(ctx, e))
}

func (r *Recorder) enqueue(e Event) {
	select {
	case r.events <- e:
	default:
		r.droppedEvents.Add(1)
	}
}

// Request counts a finished request, and keeps it one by one unless keep
// is false.
func (r *Recorder) Request(req *Request, keep bool) {
	req.mu.Lock()
	class := req.Status / 100
	key := minuteKey{req.Time.Truncate(time.Minute).Unix(), req.Method, req.Route, class}
	dur := req.DurationMS
	req.mu.Unlock()

	r.mu.Lock()
	m := r.minutes[key]
	if m == nil {
		m = &Minute{Minute: time.Unix(key.minute, 0).UTC(), Method: key.method, Route: key.route, StatusClass: class, Buckets: make([]int, len(LatencyBounds)+1)}
		r.minutes[key] = m
	}
	m.Count++
	m.DurationSum += int64(dur)
	m.DurationMax = max(m.DurationMax, dur)
	b := len(LatencyBounds)
	for i, bound := range LatencyBounds {
		if dur < bound {
			b = i
			break
		}
	}
	m.Buckets[b]++
	r.mu.Unlock()

	if !keep {
		return
	}
	req.mu.Lock()
	writeLine(r.out, &r.outMu, "request", req)
	req.mu.Unlock()
	select {
	case r.requests <- req:
	default:
		r.droppedRequests.Add(1)
	}
}

// Flush stores everything recorded so far, the current minute's counts
// too, and returns when it is done or ctx ends.
func (r *Recorder) Flush(ctx context.Context) {
	done := make(chan struct{})
	select {
	case r.flushes <- done:
	case <-ctx.Done():
		return
	}
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// Done is closed once the recorder has stored what was left after its
// context ended.
func (r *Recorder) Done() <-chan struct{} { return r.done }

func (r *Recorder) run(ctx context.Context) {
	defer close(r.done)
	// Storing goes on briefly after ctx ends, for what is still queued.
	store := context.WithoutCancel(ctx)
	r.prepare(store)
	tick := time.NewTicker(flushEvery)
	defer tick.Stop()
	hourly := time.NewTicker(time.Hour)
	defer hourly.Stop()
	for {
		select {
		case <-ctx.Done():
			final, cancel := context.WithTimeout(store, 5*time.Second)
			r.store(final, true)
			cancel()
			return
		case done := <-r.flushes:
			r.store(store, true)
			close(done)
		case <-tick.C:
			r.store(store, false)
		case <-hourly.C:
			r.prepare(store)
		}
	}
}

func (r *Recorder) prepare(ctx context.Context) {
	if err := r.sink.Prepare(ctx, time.Now()); err != nil {
		slog.Error("logs: prepare storage", "err", err)
	}
}

// store writes what is queued; all includes the current minute's counts.
func (r *Recorder) store(ctx context.Context, all bool) {
	if n, m := r.droppedEvents.Swap(0), r.droppedRequests.Swap(0); n+m > 0 {
		r.enqueue(complete(ctx, Event{Name: SystemLogDropped, Attrs: Attrs{"events": n, "requests": m}}))
	}
	for {
		events := drain(r.events)
		requests := drain(r.requests)
		if len(events) > 0 {
			r.write(ctx, "events", func(ctx context.Context) error { return r.sink.WriteEvents(ctx, events) })
		}
		if len(requests) > 0 {
			r.write(ctx, "requests", func(ctx context.Context) error { return r.sink.WriteRequests(ctx, requests) })
		}
		if len(events) < batchSize && len(requests) < batchSize {
			break
		}
	}
	if minutes := r.takeMinutes(all); len(minutes) > 0 {
		r.write(ctx, "minutes", func(ctx context.Context) error { return r.sink.AddMinutes(ctx, minutes) })
	}
}

// write stores one batch, trying once more after preparing the storage:
// the day may have turned before its partition was made.
func (r *Recorder) write(ctx context.Context, what string, f func(context.Context) error) {
	err := f(ctx)
	if err != nil {
		r.prepare(ctx)
		err = f(ctx)
	}
	if err != nil {
		// Not through slog with ctx: that would make an event of it, to
		// be stored the same way.
		slog.Error("logs: store "+what, "err", err)
	}
}

func drain[T any](ch chan T) []T {
	var out []T
	for len(out) < batchSize {
		select {
		case v := <-ch:
			out = append(out, v)
		default:
			return out
		}
	}
	return out
}

// takeMinutes removes the counts of minutes that are over, or of all.
func (r *Recorder) takeMinutes(all bool) []Minute {
	current := time.Now().Truncate(time.Minute).Unix()
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Minute
	for key, m := range r.minutes {
		if all || key.minute < current {
			out = append(out, *m)
			delete(r.minutes, key)
		}
	}
	return out
}
