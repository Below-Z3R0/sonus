package obs

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// reset deja el registro global en blanco para cada test.
func reset(t *testing.T) {
	t.Helper()
	Default.Requests.Store(0)
	Default.Errors.Store(0)
	Default.DurationMS.Store(0)
	latency = &routes{items: map[string]*window{}}
	rtf = &rtfStore{byKind: map[string]*rtfAccum{}}
	queueSource.Store(nil)
}

func TestPercentilesSerieConocida(t *testing.T) {
	reset(t)
	w := &window{}
	for i := 1; i <= 100; i++ {
		w.add(float64(i))
	}
	st := w.stats()
	if st.Count != 100 {
		t.Fatalf("count = %d", st.Count)
	}
	if st.P50MS != 50 {
		t.Fatalf("p50 = %v", st.P50MS)
	}
	if st.P95MS != 95 {
		t.Fatalf("p95 = %v", st.P95MS)
	}
	if st.MaxMS != 100 {
		t.Fatalf("max = %v", st.MaxMS)
	}
	if st.MeanMS != 50.5 {
		t.Fatalf("mean = %v", st.MeanMS)
	}
}

func TestPercentileSerieVacia(t *testing.T) {
	if got := percentile(nil, 95); got != 0 {
		t.Fatalf("percentile = %v", got)
	}
}

func TestVentanaConservaLasUltimasMuestras(t *testing.T) {
	reset(t)
	w := &window{}
	for i := 1; i <= LatencyWindowSize+10; i++ {
		w.add(float64(i))
	}
	st := w.stats()
	if st.Count != LatencyWindowSize+10 {
		t.Fatalf("count = %d", st.Count)
	}
	if st.P50MS != 138 {
		t.Fatalf("p50 = %v", st.P50MS)
	}
	if st.P95MS != 254 {
		t.Fatalf("p95 = %v", st.P95MS)
	}
	if st.MaxMS != float64(LatencyWindowSize+10) {
		t.Fatalf("max = %v", st.MaxMS)
	}
}

func TestLatenciaPorRuta(t *testing.T) {
	reset(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/speech", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/v1/voices", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Middleware(mux)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/speech", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/voices", nil))

	rep := Current()
	if len(rep.Latency.Routes) != 2 {
		t.Fatalf("rutas = %#v", rep.Latency.Routes)
	}
	speech, ok := rep.Latency.Routes["/v1/speech"]
	if !ok {
		t.Fatalf("falta la ruta /v1/speech: %#v", rep.Latency.Routes)
	}
	if speech.Count != 1 {
		t.Fatalf("count = %d", speech.Count)
	}
	if rep.Latency.Window != LatencyWindowSize {
		t.Fatalf("window = %d", rep.Latency.Window)
	}
}

func TestRTFConDuracionConocida(t *testing.T) {
	reset(t)
	RecordRTF("asr", 10, 5)
	RecordRTF("asr", 20, 5)

	rep := Current()
	asr, ok := rep.RTF.ByKind["asr"]
	if !ok {
		t.Fatalf("falta el tipo asr: %#v", rep.RTF.ByKind)
	}
	if asr.Count != 2 {
		t.Fatalf("count = %d", asr.Count)
	}
	if asr.Mean != 3 {
		t.Fatalf("mean = %v", asr.Mean)
	}
	if asr.Min != 2 || asr.Max != 4 {
		t.Fatalf("min/max = %v/%v", asr.Min, asr.Max)
	}
	if asr.Aggregate != 3 {
		t.Fatalf("aggregate = %v", asr.Aggregate)
	}
	if asr.AudioSecondsTotal != 30 || asr.ProcessingSecondsTotal != 10 {
		t.Fatalf("totales = %v/%v", asr.AudioSecondsTotal, asr.ProcessingSecondsTotal)
	}
	if rep.RTF.Overall.Count != 2 || rep.RTF.Overall.Mean != 3 {
		t.Fatalf("overall = %#v", rep.RTF.Overall)
	}
}

func TestRTFSinDuracionNoSeRegistra(t *testing.T) {
	reset(t)
	RecordRTF("tts", 0, 5)
	RecordRTF("tts", 10, 0)
	if got := Current().RTF.Overall.Count; got != 0 {
		t.Fatalf("count = %d", got)
	}
}

func TestAudioSeconds(t *testing.T) {
	if got := AudioSeconds(48000, 24000); got != 2 {
		t.Fatalf("audio seconds = %v", got)
	}
	if got := AudioSeconds(0, 24000); got != 0 {
		t.Fatalf("audio seconds = %v", got)
	}
	if got := AudioSeconds(100, 0); got != 0 {
		t.Fatalf("audio seconds = %v", got)
	}
}

type fakeQueue struct {
	queued   int
	running  int
	capacity int
}

func (f fakeQueue) QueuedJobs() int   { return f.queued }
func (f fakeQueue) RunningJobs() int  { return f.running }
func (f fakeQueue) JobCapacity() int  { return f.capacity }

func TestProfundidadDeCola(t *testing.T) {
	reset(t)
	SetQueueSource(fakeQueue{queued: 2, running: 1, capacity: 50})
	jobs := Current().Jobs
	if jobs.Depth != 3 {
		t.Fatalf("depth = %d", jobs.Depth)
	}
	if jobs.Queued != 2 || jobs.Running != 1 || jobs.Capacity != 50 {
		t.Fatalf("jobs = %#v", jobs)
	}
}

func TestSnapshotConservaLosCamposExistentes(t *testing.T) {
	reset(t)
	snap := Snapshot()
	for _, key := range []string{"requests", "errors", "duration_ms", "latency", "rtf", "jobs"} {
		if _, ok := snap[key]; !ok {
			t.Errorf("falta la clave %q", key)
		}
	}
}

func TestPrometheus(t *testing.T) {
	reset(t)
	RecordRTF("tts", 12, 6)
	SetQueueSource(fakeQueue{queued: 1, capacity: 50})
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/speech", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	Middleware(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/speech", nil))

	text := Prometheus()
	for _, want := range []string{
		"sonus_http_requests_total",
		"sonus_http_latency_p50_ms{route=\"/v1/speech\"}",
		"sonus_http_latency_p95_ms{route=\"/v1/speech\"}",
		"sonus_rtf_ratio{kind=\"tts\"}",
		"sonus_jobs_queue_depth",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("falta %q en:\n%s", want, text)
		}
	}
}

type flushWriter struct {
	http.ResponseWriter
	flushes int
}

func (w *flushWriter) Flush() {
	w.flushes++
}

func TestStatusRecorderConservaFlusher(t *testing.T) {
	w := &flushWriter{ResponseWriter: httptest.NewRecorder()}
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	flusher, ok := any(rec).(http.Flusher)
	if !ok {
		t.Fatal("el recorder no implementa http.Flusher")
	}
	flusher.Flush()
	if w.flushes != 1 {
		t.Fatalf("flushes = %d", w.flushes)
	}
}

func TestStatusRecorderConservaHijacker(t *testing.T) {
	reset(t)
	srv := httptest.NewServer(Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Error("el recorder no implementa http.Hijacker")
			return
		}
		conn, buf, err := hijacker.Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		defer conn.Close()
		_, _ = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\n\r\n")
		_ = buf.Flush()
	})))
	defer srv.Close()

	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte("GET /v1/stream HTTP/1.1\r\nHost: sonus\r\n\r\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 256)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(buf[:n]), "101 Switching Protocols") {
		t.Fatalf("respuesta = %q", string(buf[:n]))
	}
}
