package obs

import (
	"math"
	"net/http"
	"sort"
	"sync"
)

// LatencyWindowSize es cuántas duraciones recientes guarda cada ruta.
const LatencyWindowSize = 256

// LatencyStats resume la latencia observada en una ruta.
type LatencyStats struct {
	Count  int     `json:"count"`
	P50MS  float64 `json:"p50_ms"`
	P95MS  float64 `json:"p95_ms"`
	MaxMS  float64 `json:"max_ms"`
	MeanMS float64 `json:"mean_ms"`
}

// LatencyReport agrupa la latencia de todas las rutas vistas.
type LatencyReport struct {
	Window int                     `json:"window"`
	Routes map[string]LatencyStats `json:"routes"`
}

// window conserva las últimas duraciones de una ruta en un anillo.
type window struct {
	mu      sync.Mutex
	samples []float64
	next    int
	count   int
	sum     float64
	max     float64
}

// add guarda una duración en milisegundos. Las duraciones no finitas o
// negativas se descartan: NaN e Inf no son JSON válidos y envenenarían el
// percentil y el promedio de la ruta.
func (w *window) add(ms float64) {
	if !isFinite(ms) || ms < 0 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.count++
	w.sum += ms
	if ms > w.max {
		w.max = ms
	}
	if len(w.samples) < LatencyWindowSize {
		w.samples = append(w.samples, ms)
	} else {
		w.samples[w.next] = ms
		w.next = (w.next + 1) % LatencyWindowSize
	}
}

// stats calcula el resumen de la ventana. El count, el máximo y el promedio
// describen todas las requests de la ruta; los percentiles, las últimas 256.
func (w *window) stats() LatencyStats {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := LatencyStats{Count: w.count, MaxMS: finiteOrZero(w.max)}
	if w.count > 0 {
		out.MeanMS = finiteOrZero(w.sum / float64(w.count))
	}
	if len(w.samples) == 0 {
		return out
	}
	sorted := make([]float64, len(w.samples))
	copy(sorted, w.samples)
	sort.Float64s(sorted)
	out.P50MS = percentile(sorted, 50)
	out.P95MS = percentile(sorted, 95)
	return out
}

// percentile devuelve el valor con definición nearest-rank de una serie ordenada.
func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(math.Ceil(p/100*float64(len(sorted)))) - 1
	switch {
	case rank < 0:
		rank = 0
	case rank >= len(sorted):
		rank = len(sorted) - 1
	}
	return sorted[rank]
}

// routes reparte las ventanas de latencia por ruta.
type routes struct {
	mu    sync.Mutex
	items map[string]*window
}

var latency = &routes{items: map[string]*window{}}

// record guarda la latencia de una request en su ruta.
func (r *routes) record(route string, ms float64) {
	r.mu.Lock()
	w, ok := r.items[route]
	if !ok {
		w = &window{}
		r.items[route] = w
	}
	r.mu.Unlock()
	w.add(ms)
}

// reset vacía el registro de rutas sin reemplazar el puntero global: una
// request en vuelo lee el global y el cambio de puntero sería una carrera.
func (r *routes) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = map[string]*window{}
}

// snapshot devuelve los percentiles de cada ruta.
func (r *routes) snapshot() LatencyReport {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := LatencyReport{Window: LatencyWindowSize, Routes: make(map[string]LatencyStats, len(r.items))}
	for route, w := range r.items {
		out.Routes[route] = w.stats()
	}
	return out
}

// routeLabel identifica la ruta servida con el patrón del mux.
func routeLabel(r *http.Request) string {
	if r.Pattern != "" {
		return r.Pattern
	}
	return "unmatched"
}
