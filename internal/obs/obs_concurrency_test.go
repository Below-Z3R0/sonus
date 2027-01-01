package obs

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// TestSnapshotConcurrenteConRegistrosNoSeRompe es el test de concurrencia del
// módulo: mientras se registran requests y operaciones de voz, el snapshot se
// lee en paralelo. Con -race es el que prueba que los mutex están bien.
func TestSnapshotConcurrenteConRegistrosNoSeRompe(t *testing.T) {
	resetEdge(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/concurrente", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Middleware(mux)

	const writers = 8
	const perWriter = 50

	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < perWriter; j++ {
				h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/concurrente", nil))
				RecordRTF("tts", 2, 1)
			}
		}()
	}

	done := make(chan struct{})
	var readers sync.WaitGroup
	for i := 0; i < 4; i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-done:
					return
				default:
					snap := Snapshot()
					for _, key := range []string{"requests", "errors", "duration_ms", "latency", "rtf", "jobs"} {
						if _, ok := snap[key]; !ok {
							t.Errorf("el snapshot perdió la clave %q", key)
							return
						}
					}
					_ = Current()
				}
			}
		}()
	}

	wg.Wait()
	close(done)
	readers.Wait()

	const total = writers * perWriter
	if got := Default.Requests.Load(); got != total {
		t.Fatalf("requests = %d, se esperaban %d", got, total)
	}
	rep := Current()
	stats, ok := rep.Latency.Routes["/v1/concurrente"]
	if !ok {
		t.Fatalf("falta la ruta /v1/concurrente: %#v", rep.Latency.Routes)
	}
	if stats.Count != total {
		t.Fatalf("count de la ruta = %d, se esperaban %d", stats.Count, total)
	}
	if rep.RTF.Overall.Count != total {
		t.Fatalf("overall.count = %d, se esperaban %d", rep.RTF.Overall.Count, total)
	}
	if rep.RTF.ByKind["tts"].Mean != 2 {
		t.Fatalf("mean = %v", rep.RTF.ByKind["tts"].Mean)
	}
}

// TestSetQueueSourceConcurrenteConSnapshot comprueba que registrar la fuente
// de cola mientras se leen snapshots no deja la fuente a medio publicar.
func TestSetQueueSourceConcurrenteConSnapshot(t *testing.T) {
	resetEdge(t)
	SetQueueSource(edgeQueue{queued: 1, running: 1, capacity: 10})

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				SetQueueSource(edgeQueue{queued: j, running: j, capacity: 10})
				_ = Current().Jobs
			}
		}()
	}
	wg.Wait()

	jobs := Current().Jobs
	if jobs.Capacity != 10 {
		t.Fatalf("capacity = %d", jobs.Capacity)
	}
}
