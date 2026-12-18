package audit

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/egiwibowo13/weir/internal/platform/clock"
)

type fakeStore struct {
	mu      sync.Mutex
	fail    bool
	stored  int
	largest int
}

func (s *fakeStore) insert(_ context.Context, batch []pending) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("down")
	}
	s.stored += len(batch)
	s.largest = max(s.largest, len(batch))
	return nil
}

func (s *fakeStore) set(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = fail
}

func (s *fakeStore) count() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stored, s.largest
}

func testWriter(s store, size int) *writer {
	return newWriter(s, clock.System{}, slog.New(slog.DiscardHandler), nil, size)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("never: " + what)
		}
	}
}

func TestFullQueue(t *testing.T) {
	ctx := context.Background()
	w := testWriter(&fakeStore{}, 2) // nothing reads the queue
	a, err := w.Reserve(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(Event{}) // the second place
	if _, err := w.Reserve(ctx, true); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("strict on a full queue: %v", err)
	}
	start := time.Now()
	w.Write(Event{}) // waits, then drops
	if took := time.Since(start); took < fullWait || took > 20*fullWait {
		t.Errorf("waited %v", took)
	}
	if got := testutil.ToFloat64(w.dropped); got != 1 {
		t.Errorf("dropped %v", got)
	}
	a.Release()
	a.Write(Event{}) // released: nothing happens
	if len(w.queue) != 1 {
		t.Errorf("queued %d", len(w.queue))
	}
	if _, err := w.Reserve(ctx, true); err != nil {
		t.Errorf("after release: %v", err)
	}
}

func TestFailingDatabase(t *testing.T) {
	s := &fakeStore{fail: true}
	w := testWriter(s, queueSize)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.run(ctx)
	}()
	w.Write(Event{})
	eventually(t, "strict refused", func() bool {
		slot, err := w.Reserve(context.Background(), true)
		if err == nil {
			slot.Release()
		}
		return errors.Is(err, ErrUnavailable)
	})
	// Other modes go on, and nothing is lost when the database returns.
	for range 1200 {
		w.Write(Event{})
	}
	s.set(false)
	eventually(t, "all stored", func() bool { n, _ := s.count(); return n == 1201 })
	if _, largest := s.count(); largest > batchSize {
		t.Errorf("batch of %d", largest)
	}
	if _, err := w.Reserve(context.Background(), true); err != nil {
		t.Errorf("after recovery: %v", err)
	}
	cancel()
	<-done
}

func TestShutdownWritesTheRest(t *testing.T) {
	s := &fakeStore{}
	w := testWriter(s, queueSize)
	for range 1300 {
		w.Write(Event{})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.run(ctx)
	if n, _ := s.count(); n != 1300 {
		t.Errorf("stored %d", n)
	}
}

// A database that fails for a moment at shutdown loses nothing.
func TestShutdownRetriesTheDatabase(t *testing.T) {
	s := &fakeStore{fail: true}
	w := testWriter(s, queueSize)
	for range 10 {
		w.Write(Event{})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.run(ctx)
	}()
	time.Sleep(3 * interval) // a few failed tries
	s.set(false)
	<-done
	if n, _ := s.count(); n != 10 {
		t.Errorf("stored %d", n)
	}
	if got := testutil.ToFloat64(w.dropped); got != 0 {
		t.Errorf("dropped %v", got)
	}
}

// A request still running at shutdown keeps its place, and its event is waited
// for.
func TestShutdownWaitsForReservedEvents(t *testing.T) {
	s := &fakeStore{}
	w := testWriter(s, queueSize)
	written, err := w.Reserve(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	released, err := w.Reserve(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.run(ctx)
	}()
	select {
	case <-done:
		t.Fatal("did not wait")
	case <-time.After(100 * time.Millisecond):
	}
	written.Write(Event{})
	released.Release()
	<-done
	if n, _ := s.count(); n != 1 {
		t.Errorf("stored %d", n)
	}
}
