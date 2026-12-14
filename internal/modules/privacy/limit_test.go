package privacy

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type gatedEngine struct{ entered, release chan struct{} }

func (g gatedEngine) Scan(context.Context, []string) (ScanResult, error) {
	g.entered <- struct{}{}
	<-g.release
	return ScanResult{}, nil
}

func TestLargeScansTakeTurns(t *testing.T) {
	gate := gatedEngine{make(chan struct{}, 100), make(chan struct{})}
	l := limit(gate).(*limited)
	huge := []string{strings.Repeat("a", int(l.slots)*slotBytes)} // takes every slot
	done := make(chan error, 2)
	go func() {
		_, err := l.Scan(context.Background(), huge)
		done <- err
	}()
	<-gate.entered

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.Scan(ctx, []string{strings.Repeat("a", largeScan+1)}); !errors.Is(err, context.Canceled) {
		t.Errorf("a second large scan did not wait: %v", err)
	}
	// A small one goes ahead.
	go func() {
		_, err := l.Scan(context.Background(), []string{"hi"})
		done <- err
	}()
	<-gate.entered
	close(gate.release)
	for range 2 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}
