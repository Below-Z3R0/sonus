package obs

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestPrometheusEscapaCaracteresRarosEnLasEtiquetas comprueba que un tipo de
// operación con comilla, barra invertida y salto de línea no rompe el formato
// de texto Prometheus ni inyecta líneas nuevas.
func TestPrometheusEscapaCaracteresRarosEnLasEtiquetas(t *testing.T) {
	resetEdge(t)
	RecordRTF("a\"b\\c\nd", 4, 2)

	text := Prometheus()
	want := `sonus_rtf_ratio{kind="a\"b\\c\nd"}`
	if !strings.Contains(text, want) {
		t.Fatalf("falta %q en:\n%s", want, text)
	}
	for _, line := range strings.Split(text, "\n") {
		// Las líneas # HELP y # TYPE nombran la métrica pero no llevan label.
		if strings.HasPrefix(line, "# ") || !strings.Contains(line, "sonus_rtf_ratio") {
			continue
		}
		if strings.Count(line, "{") != 1 || strings.Count(line, "}") != 1 {
			t.Fatalf("línea con etiqueta rota: %q", line)
		}
	}
}

// TestPrometheusNoPublicaRatioCeroParaTiposSinOperaciones falla cuando una
// operación descartada deja el tipo publicado con ratio 0, que Prometheus
// lee como una velocidad infinita.
func TestPrometheusNoPublicaRatioCeroParaTiposSinOperaciones(t *testing.T) {
	resetEdge(t)
	RecordRTF("tts", 0, 5)

	text := Prometheus()
	if strings.Contains(text, `sonus_rtf_ratio{kind="tts"}`) {
		t.Fatalf("se publicó un ratio 0 para un tipo sin operaciones:\n%s", text)
	}
}

// TestPrometheusPublicaLatenciaPorRutaOrdenada comprueba que las rutas salen
// ordenadas y con la serie de conteo por ruta.
func TestPrometheusPublicaLatenciaPorRutaOrdenada(t *testing.T) {
	resetEdge(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/z", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/v1/a", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Middleware(mux)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/z", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/a", nil))

	text := Prometheus()
	ia := strings.Index(text, `sonus_http_latency_p50_ms{route="/v1/a"}`)
	iz := strings.Index(text, `sonus_http_latency_p50_ms{route="/v1/z"}`)
	if ia < 0 || iz < 0 {
		t.Fatalf("faltan las series de latencia:\n%s", text)
	}
	if ia > iz {
		t.Fatalf("las rutas no salen ordenadas:\n%s", text)
	}
	if !strings.Contains(text, `sonus_http_route_requests_total{route="/v1/a"} 1`) {
		t.Fatalf("falta el conteo por ruta:\n%s", text)
	}
}

// TestPrometheusFormateaLosValoresSinNotacionCientifica comprueba el formato
// de los valores: sin notación científica.
func TestPrometheusFormateaLosValoresSinNotacionCientifica(t *testing.T) {
	resetEdge(t)
	RecordRTF("tts", 1e-9, 1)

	text := Prometheus()
	if strings.Contains(text, "e-0") || strings.Contains(text, "E-0") {
		t.Fatalf("el valor se publicó en notación científica:\n%s", text)
	}
	if !strings.Contains(text, `sonus_rtf_ratio{kind="tts"} 0.000000001`) {
		t.Fatalf("falta el ratio con todos sus decimales:\n%s", text)
	}
}

// TestPrometheusPublicaElContadorDeErrores comprueba que el contador de
// errores sale en el texto Prometheus.
func TestPrometheusPublicaElContadorDeErrores(t *testing.T) {
	resetEdge(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/error", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	Middleware(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/error", nil))

	text := Prometheus()
	if !strings.Contains(text, "sonus_http_errors_total 1") {
		t.Fatalf("falta el contador de errores:\n%s", text)
	}
}
