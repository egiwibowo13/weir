package privacy

import (
	"context"
	"runtime"

	"golang.org/x/sync/semaphore"
)

// Detector time limits are wall clock time, so too many large scans at once
// would make detectors miss their data. Small ones are not held, as they are
// quick and may wait on the NER service.
const (
	largeScan = 64 << 10
	slotBytes = 1 << 20
)

type limited struct {
	engine Engine
	slots  int64
	free   *semaphore.Weighted
}

func limit(engine Engine) Engine {
	slots := int64(max(1, runtime.GOMAXPROCS(0)/2))
	return &limited{engine: engine, slots: slots, free: semaphore.NewWeighted(slots)}
}

// Scan implements Engine. A large request waits for its turn.
func (l *limited) Scan(ctx context.Context, texts []string) (ScanResult, error) {
	size := 0
	for _, text := range texts {
		size += len(text)
	}
	if size <= largeScan {
		return l.engine.Scan(ctx, texts)
	}
	weight := min(l.slots, int64(1+size/slotBytes))
	if err := l.free.Acquire(ctx, weight); err != nil {
		return ScanResult{}, err
	}
	defer l.free.Release(weight)
	return l.engine.Scan(ctx, texts)
}
