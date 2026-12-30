# Tests — obs

## Cómo correrlos

```bash
go test ./internal/obs/ -v
```

## Casos

| Test | Qué prueba | Entrada | Salida esperada |
|---|---|---|---|
| `TestPercentilesSerieConocida` | Los percentiles salen de la serie, no del redondeo | 100 muestras de 1 a 100 ms | p50 50, p95 95, max 100, mean 50.5, count 100 |
| `TestPercentileSerieVacia` | El percentil de una serie vacía no rompe | serie vacía | 0 |
| `TestVentanaConservaLasUltimasMuestras` | La ventana descarta lo más viejo | 266 muestras | count 266; p50 y p95 calculados sobre las 256 últimas |
| `TestLatenciaPorRuta` | La latencia se agrupa por patrón del mux | dos requests a rutas distintas | una entrada por ruta, con `count` 1 y ventana 256 |
| `TestRTFConDuracionConocida` | El RTF es audio sobre procesamiento | 10 s de audio en 5 s y 20 s en 5 s | mean 3, min 2, max 4, aggregate 3, totales 30 s y 10 s |
| `TestRTFSinDuracionNoSeRegistra` | Una operación sin audio o sin tiempo no cuenta | 0 s de audio, 0 s de procesamiento | count 0 |
| `TestAudioSeconds` | La conversión de samples a segundos | 48000 samples a 24 kHz | 2 s; 0 con samples o sample rate inválidos |
| `TestProfundidadDeCola` | La cola se lee de la fuente registrada | 2 en cola, 1 corriendo, tope 50 | depth 3, queued 2, running 1, capacity 50 |
| `TestSnapshotConservaLosCamposExistentes` | El JSON nuevo no rompe el viejo | snapshot vacío | `requests`, `errors`, `duration_ms`, `latency`, `rtf` y `jobs` presentes |
| `TestPrometheus` | El render Prometheus trae las series esperadas | un request, un RTF y una cola | `sonus_http_requests_total`, p50 y p95 con label de ruta, `sonus_rtf_ratio` y `sonus_jobs_queue_depth` |
| `TestStatusRecorderConservaFlusher` | El recorder sigue implementando `http.Flusher` | recorder sobre un writer que cuenta flushes | 1 flush |
| `TestStatusRecorderConservaHijacker` | El recorder sigue implementando `http.Hijacker` | request real contra un server de test | respuesta `101 Switching Protocols` |

## Qué NO está cubierto

- El RTF de los motores: `internal/auris/engine` y `internal/vox/engine` reportan a `obs`, pero
  cargan Whisper (1600 MB) o Kokoro para hacerlo. Con audio real el valor se verifica a mano
  (verificar).
- La latencia con tráfico real: los tests miden la agrupación por ruta, no la distribución de una
  carga sostenida.
- La fuente de cola real: el test de `internal/obs` usa un doble; el conteo sobre jobs reales está
  en `internal/jobs/queue_test.go`.
