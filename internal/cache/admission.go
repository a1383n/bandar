package cache

import (
	"context"
	"slices"
	"time"
)

type ticket struct {
	slots    chan struct{}
	ready    chan struct{}
	deadline time.Time
}

// Hold e.mu while reserving or releasing both limits. A repository waiting
// for its own capacity must never consume a global download slot.
func (e *Engine) reserve(slots chan struct{}) bool {
	if len(e.slots) == cap(e.slots) || slots != nil && len(slots) == cap(slots) {
		return false
	}
	e.slots <- struct{}{}
	if slots != nil {
		slots <- struct{}{}
	}
	return true
}

func (e *Engine) admit(slots chan struct{}) (*ticket, error) {
	if err := e.ctx.Err(); err != nil {
		return nil, err
	}
	if e.reserve(slots) {
		return nil, nil
	}
	if len(e.queue) >= e.QueueLimit {
		return nil, ErrBusy
	}
	t := &ticket{slots: slots, ready: make(chan struct{}), deadline: time.Now().Add(e.QueueTimeout)}
	e.queue = append(e.queue, t)
	return t, nil
}

func (e *Engine) release(slots chan struct{}) {
	<-e.slots
	if slots != nil {
		<-slots
	}
	// Hand the free slot to the oldest eligible request.
	if len(e.queue) == 0 || e.ctx.Err() != nil {
		return
	}
	now := time.Now()
	for i, t := range e.queue {
		if now.Before(t.deadline) && e.reserve(t.slots) {
			e.queue = slices.Delete(e.queue, i, i+1)
			close(t.ready)
			return
		}
	}
}

func (e *Engine) wait(ctx context.Context, t *ticket) error {
	if t == nil {
		return nil
	}
	timer := time.NewTimer(time.Until(t.deadline))
	defer timer.Stop()
	var err error
	select {
	case <-t.ready:
		return nil
	case <-ctx.Done():
		err = ctx.Err()
	case <-e.ctx.Done():
		err = e.ctx.Err()
	case <-timer.C:
		err = ErrBusy
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if i := slices.Index(e.queue, t); i >= 0 {
		e.queue = slices.Delete(e.queue, i, i+1)
	} else {
		// Admission raced cancellation or timeout.
		e.release(t.slots)
	}
	return err
}
