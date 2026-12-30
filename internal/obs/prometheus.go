package obs

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Prometheus renders el estado del registro en formato de texto Prometheus.
func Prometheus() string {
	st := Current()
	var b strings.Builder
	counter := func(name, help string, value float64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s counter\n%s %s\n", name, help, name, name, formatFloat(value))
	}
	gauge := func(name, help string, value float64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n%s %s\n", name, help, name, name, formatFloat(value))
	}

	counter("sonus_http_requests_total", "Requests HTTP atendidos.", float64(st.Requests))
	counter("sonus_http_errors_total", "Responses HTTP con estado 400 o más.", float64(st.Errors))
	counter("sonus_http_duration_ms_total", "Duración acumulada de las requests en milisegundos.", float64(st.DurationMS))

	routes := make([]string, 0, len(st.Latency.Routes))
	for route := range st.Latency.Routes {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	if len(routes) > 0 {
		fmt.Fprint(&b, "# HELP sonus_http_latency_p50_ms Percentil 50 de la latencia por ruta.\n# TYPE sonus_http_latency_p50_ms gauge\n")
		fmt.Fprint(&b, "# HELP sonus_http_latency_p95_ms Percentil 95 de la latencia por ruta.\n# TYPE sonus_http_latency_p95_ms gauge\n")
		fmt.Fprint(&b, "# HELP sonus_http_route_requests_total Requests atendidos por ruta.\n# TYPE sonus_http_route_requests_total counter\n")
		for _, route := range routes {
			rs := st.Latency.Routes[route]
			label := fmt.Sprintf("{route=\"%s\"}", escapeLabel(route))
			fmt.Fprintf(&b, "sonus_http_latency_p50_ms%s %s\n", label, formatFloat(rs.P50MS))
			fmt.Fprintf(&b, "sonus_http_latency_p95_ms%s %s\n", label, formatFloat(rs.P95MS))
			fmt.Fprintf(&b, "sonus_http_route_requests_total%s %d\n", label, rs.Count)
		}
	}

	kinds := make([]string, 0, len(st.RTF.ByKind))
	for kind := range st.RTF.ByKind {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	if len(kinds) > 0 {
		fmt.Fprint(&b, "# HELP sonus_rtf_ratio RTF: tiempo de audio sobre tiempo de procesamiento.\n# TYPE sonus_rtf_ratio gauge\n")
		fmt.Fprint(&b, "# HELP sonus_rtf_operations_total Operaciones de voz medidas.\n# TYPE sonus_rtf_operations_total counter\n")
		fmt.Fprint(&b, "# HELP sonus_rtf_audio_seconds_total Segundos de audio procesados.\n# TYPE sonus_rtf_audio_seconds_total counter\n")
		fmt.Fprint(&b, "# HELP sonus_rtf_processing_seconds_total Segundos de procesamiento.\n# TYPE sonus_rtf_processing_seconds_total counter\n")
		for _, kind := range kinds {
			rs := st.RTF.ByKind[kind]
			label := fmt.Sprintf("{kind=\"%s\"}", escapeLabel(kind))
			fmt.Fprintf(&b, "sonus_rtf_ratio%s %s\n", label, formatFloat(rs.Mean))
			fmt.Fprintf(&b, "sonus_rtf_operations_total%s %d\n", label, rs.Count)
			fmt.Fprintf(&b, "sonus_rtf_audio_seconds_total%s %s\n", label, formatFloat(rs.AudioSecondsTotal))
			fmt.Fprintf(&b, "sonus_rtf_processing_seconds_total%s %s\n", label, formatFloat(rs.ProcessingSecondsTotal))
		}
	}

	gauge("sonus_jobs_queue_depth", "Jobs no terminados: en cola más en ejecución.", float64(st.Jobs.Depth))
	gauge("sonus_jobs_queued", "Jobs esperando su turno.", float64(st.Jobs.Queued))
	gauge("sonus_jobs_running", "Jobs en ejecución.", float64(st.Jobs.Running))
	gauge("sonus_jobs_capacity", "Tope de jobs retenidos por el registro.", float64(st.Jobs.Capacity))

	return b.String()
}

// escapeLabel escapa el valor de una etiqueta Prometheus.
func escapeLabel(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	return strings.ReplaceAll(v, "\n", `\n`)
}

// formatFloat escribe un float sin notación científica.
func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
