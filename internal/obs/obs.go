// Package obs keeps the request counters and the quality metrics exposed by
// both daemons.
package obs

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

type Stats struct {
	Requests   atomic.Uint64
	Errors     atomic.Uint64
	DurationMS atomic.Int64
}

var Default Stats

// State agrupa el estado del registro para publicarlo.
type State struct {
	Requests   uint64
	Errors     uint64
	DurationMS int64
	Latency    LatencyReport
	RTF        RTFReport
	Jobs       QueueStats
}

func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		Default.Requests.Add(1)
		next.ServeHTTP(rec, r)
		elapsed := time.Since(start)
		Default.DurationMS.Add(elapsed.Milliseconds())
		if rec.status >= http.StatusBadRequest {
			Default.Errors.Add(1)
		}
		latency.record(routeLabel(r), float64(elapsed.Microseconds())/1000)
	})
}

// Current devuelve el estado del registro.
func Current() State {
	return State{
		Requests:   Default.Requests.Load(),
		Errors:     Default.Errors.Load(),
		DurationMS: Default.DurationMS.Load(),
		Latency:    latency.snapshot(),
		RTF:        rtf.snapshot(),
		Jobs:       queueSnapshot(),
	}
}

func Snapshot() map[string]any {
	st := Current()
	return map[string]any{
		"requests":    st.Requests,
		"errors":      st.Errors,
		"duration_ms": st.DurationMS,
		"latency":     st.Latency,
		"rtf":         st.RTF,
		"jobs":        st.Jobs,
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijacking no soportado")
	}
	return h.Hijack()
}
