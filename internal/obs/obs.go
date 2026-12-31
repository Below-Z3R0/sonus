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
	Requests atomic.Uint64
	Errors   atomic.Uint64
	// DurationMicros acumula la duración de las requests en microsegundos:
	// truncar cada request a milisegundos enteros perdía la fracción.
	DurationMicros atomic.Int64
}

var Default Stats

// State agrupa el estado del registro para publicarlo.
type State struct {
	Requests uint64
	Errors   uint64
	// DurationMS es la duración acumulada en milisegundos.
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
		finished := false
		defer func() {
			elapsed := time.Since(start)
			Default.DurationMicros.Add(elapsed.Microseconds())
			if !finished || rec.status >= http.StatusBadRequest {
				Default.Errors.Add(1)
			}
			latency.record(routeLabel(r), float64(elapsed.Microseconds())/1000)
		}()
		next.ServeHTTP(rec, r)
		finished = true
	})
}

// Current devuelve el estado del registro.
func Current() State {
	return State{
		Requests:   Default.Requests.Load(),
		Errors:     Default.Errors.Load(),
		DurationMS: Default.DurationMicros.Load() / 1000,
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
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if !r.wroteHeader {
		r.wroteHeader = true
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Hijack() (conn net.Conn, buf *bufio.ReadWriter, err error) {
	h, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijacking no soportado")
	}
	return h.Hijack()
}
