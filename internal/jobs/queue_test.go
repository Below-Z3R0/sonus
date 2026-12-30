package jobs

import (
	"context"
	"testing"
	"time"
)

func TestProfundidadDeCola(t *testing.T) {
	m := New("", 10)
	if m.JobCapacity() != 10 {
		t.Fatalf("capacity = %d", m.JobCapacity())
	}
	if m.QueuedJobs() != 0 || m.RunningJobs() != 0 {
		t.Fatalf("queued/running = %d/%d", m.QueuedJobs(), m.RunningJobs())
	}

	release := make(chan struct{})
	started := make(chan struct{})
	m.Start("test", nil, context.Background(), func(context.Context) (any, error) {
		close(started)
		<-release
		return "ok", nil
	})
	<-started

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && m.RunningJobs() != 1 {
		time.Sleep(5 * time.Millisecond)
	}
	if m.RunningJobs() != 1 {
		t.Fatalf("running = %d", m.RunningJobs())
	}
	if m.QueuedJobs() != 0 {
		t.Fatalf("queued = %d", m.QueuedJobs())
	}

	close(release)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && m.RunningJobs() != 0 {
		time.Sleep(5 * time.Millisecond)
	}
	if m.RunningJobs() != 0 {
		t.Fatalf("running = %d", m.RunningJobs())
	}
}

func TestCuentaLosJobsEnCola(t *testing.T) {
	m := New("", 10)
	m.mu.Lock()
	m.jobs["a"] = &Job{ID: "a", State: Queued}
	m.jobs["b"] = &Job{ID: "b", State: Running}
	m.jobs["c"] = &Job{ID: "c", State: Done}
	m.order = append(m.order, "a", "b", "c")
	m.mu.Unlock()

	if got := m.QueuedJobs(); got != 1 {
		t.Fatalf("queued = %d", got)
	}
	if got := m.RunningJobs(); got != 1 {
		t.Fatalf("running = %d", got)
	}
}
