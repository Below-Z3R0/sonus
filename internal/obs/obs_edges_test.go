package obs

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// resetEdge deja el registro global en blanco para los tests de bordes.
func resetEdge(t *testing.T) {
	t.Helper()
	Default.Requests.Store(0)
	Default.Errors.Store(0)
	Default.DurationMS.Store(0)
	latency = &routes{items: map[string]*window{}}
	rtf = &rtfStore{byKind: map[string]*rtfAccum{}}
	queueSource.Store(nil)
}

// TestMiddlewareNoCuentaErrorCuandoElStatusRealEs200 falla cuando el recorder
// guarda el último WriteHeader en lugar del primero: net/http ignora la segunda
// llamada, así que la respuesta real es 200 pero el contador de errores sube.
func TestMiddlewareNoCuentaErrorCuandoElStatusRealEs200(t *testing.T) {
	resetEdge(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/doble", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.WriteHeader(http.StatusInternalServerError)
	})

	Middleware(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/doble", nil))

	if got := Default.Errors.Load(); got != 0 {
		t.Fatalf("errors = %d: la respuesta real fue 200, la segunda llamada a WriteHeader la ignora net/http", got)
	}
}

// TestMiddlewareRegistraLatenciaDeUnaRequestQuePaniquea falla cuando una
// request que entra en panic queda contada en requests pero no aparece en la
// latencia por ruta ni en la duración acumulada.
func TestMiddlewareRegistraLatenciaDeUnaRequestQuePaniquea(t *testing.T) {
	resetEdge(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/panico", func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})

	func() {
		defer func() { _ = recover() }()
		Middleware(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/panico", nil))
	}()

	if got := Default.Requests.Load(); got != 1 {
		t.Fatalf("requests = %d", got)
	}
	rep := Current()
	stats, ok := rep.Latency.Routes["/v1/panico"]
	if !ok {
		t.Fatalf("la request que paniqueó no aparece en la latencia por ruta: %#v", rep.Latency.Routes)
	}
	if stats.Count != 1 {
		t.Fatalf("count = %d", stats.Count)
	}
}

// TestMiddlewareNoPierdeMilisegundosPorRequest falla cuando duration_ms
// trunca cada request a milisegundos enteros: el total acumulado pierde la
// fracción de cada una de las requests.
func TestMiddlewareNoPierdeMilisegundosPorRequest(t *testing.T) {
	resetEdge(t)
	const requests = 100
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/lenta", func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(1500 * time.Microsecond)
		w.WriteHeader(http.StatusOK)
	})
	h := Middleware(mux)

	for i := 0; i < requests; i++ {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/lenta", nil))
	}

	rep := Current()
	stats, ok := rep.Latency.Routes["/v1/lenta"]
	if !ok {
		t.Fatalf("falta la ruta /v1/lenta: %#v", rep.Latency.Routes)
	}
	reported := float64(Default.DurationMS.Load()) / requests
	if reported < stats.MeanMS*0.9 {
		t.Fatalf("duration_ms reporta %v ms por request pero la latencia promedio real es %v ms: se perdió la fracción de cada request", reported, stats.MeanMS)
	}
}

// TestMiddlewareCuentaElErrorCuandoElStatusEs500 es el control del contador de
// errores: con un único WriteHeader 500 el error tiene que quedar contado.
func TestMiddlewareCuentaElErrorCuandoElStatusEs500(t *testing.T) {
	resetEdge(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/error", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	Middleware(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/error", nil))

	if got := Default.Errors.Load(); got != 1 {
		t.Fatalf("errors = %d", got)
	}
}

// TestMiddlewareRegistraEnRutasDistintasSinColapsarLas etiqueta cada request
// con el patrón del mux: dos rutas distintas no pueden compartir ventana.
func TestMiddlewareRegistraEnRutasDistintasSinColapsarLas(t *testing.T) {
	resetEdge(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/una", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/v1/dos", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Middleware(mux)

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/una", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/dos", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/una", nil))

	rep := Current()
	if len(rep.Latency.Routes) != 2 {
		t.Fatalf("rutas = %#v", rep.Latency.Routes)
	}
	if got := rep.Latency.Routes["/v1/una"].Count; got != 2 {
		t.Fatalf("count de /v1/una = %d", got)
	}
	if got := rep.Latency.Routes["/v1/dos"].Count; got != 1 {
		t.Fatalf("count de /v1/dos = %d", got)
	}
}

// TestMiddlewareEtiquetaComoUnmatchedSinPatronDeMux documenta el límite: fuera
// de un ServeMux no hay patrón y todas las requests caen en la misma etiqueta.
func TestMiddlewareEtiquetaComoUnmatchedSinPatronDeMux(t *testing.T) {
	resetEdge(t)
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/lo-que-sea", nil))

	rep := Current()
	if _, ok := rep.Latency.Routes["unmatched"]; !ok {
		t.Fatalf("rutas = %#v, se esperaba la etiqueta unmatched", rep.Latency.Routes)
	}
}

// TestLatenciaPublicadaNuncaEsNegativa comprueba el invariante de salida: lo
// que se publica a través del middleware nunca es una latencia negativa.
func TestLatenciaPublicadaNuncaEsNegativa(t *testing.T) {
	resetEdge(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/instantanea", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Middleware(mux)
	for i := 0; i < 50; i++ {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/instantanea", nil))
	}

	for route, stats := range Current().Latency.Routes {
		if stats.P50MS < 0 || stats.P95MS < 0 || stats.MaxMS < 0 || stats.MeanMS < 0 {
			t.Fatalf("ruta %q publica una latencia negativa: %#v", route, stats)
		}
	}
}
