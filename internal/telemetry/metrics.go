// Package telemetry holds bounded, process-local observations.
package telemetry

import (
	"sync/atomic"
	"time"
)

var Bounds = [...]float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 120, 300, 600}

type Histogram struct {
	Buckets [len(Bounds) + 1]atomic.Uint64
	Nanos   atomic.Uint64
}

func (h *Histogram) Observe(d time.Duration) {
	i := 0
	for i < len(Bounds) && d.Seconds() > Bounds[i] {
		i++
	}
	h.Nanos.Add(uint64(d))
	h.Buckets[i].Add(1)
}

type Inventory struct {
	Count, Bytes int64
}
type Snapshot struct {
	Repos        map[string]Inventory
	Blobs, Saved int64
}
