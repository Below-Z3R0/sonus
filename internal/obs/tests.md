# Tests — obs

## Cómo correrlos

```bash
go test ./internal/obs/ -v
go test ./internal/obs/ -race -count=1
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

## Tests de bordes

### Cola (`queue_edges_test.go`)

| Test | Qué prueba | Entrada | Salida esperada |
|---|---|---|---|
| `TestColaSinFuenteDevuelveTodoACero` | Sin fuente registrada el snapshot no falla | registro vacío | depth, queued, running y capacity en cero |
| `TestSetQueueSourceNilDesregistraLaFuente` | `SetQueueSource(nil)` suelta la fuente anterior | una fuente con 2 en cola y 1 corriendo, después `nil` | depth 0 |
| `TestColaConNilTipadoNoRevienta` | Una fuente con nil tipado no entra en panic | `(*edgeQueuePtr)(nil)` registrado | `Current()` no entra en panic |
| `TestColaConFuenteValidaSumaQueuedYRunning` | La profundidad es la suma de cola y ejecución | 4 en cola, 3 corriendo | depth 7 |
| `TestSetQueueSourceReemplazaLaFuenteAnterior` | Registrar una fuente nueva deja de leer la vieja | dos fuentes seguidas | depth y capacity de la nueva |

### RTF (`rtf_edges_test.go`)

| Test | Qué prueba | Entrada | Salida esperada |
|---|---|---|---|
| `TestRTFRechazaNaN` | Una operación con audio NaN no envenena el promedio | NaN y después 4 s de audio en 2 s | count 1, mean 2 |
| `TestRTFRechazaInfinito` | Una operación con audio infinito no envenena el promedio | infinito y después 4 s de audio en 2 s | count 1, mean 2 |
| `TestRTFNoExponeTiposSinOperaciones` | Un tipo sin operaciones no aparece en `by_kind` | 0 s de audio en 5 s | `by_kind` sin la entrada y overall count 0 |
| `TestRTFCeroYNegativoNoSeRegistra` | Audio o procesamiento en cero o negativo no cuentan | 4 operaciones inválidas | overall count 0 y aggregate 0 |
| `TestRTFConKindVacioUsaUnknown` | El tipo vacío se agrupa bajo `unknown` | tipo `""` con 4 s de audio en 2 s | `by_kind["unknown"]` presente |
| `TestRTFConAudioNegativoNoSeRegistra` | El filtro de RTF cubre el audio negativo | -4 s de audio en 2 s | overall count 0 |
| `TestAudioSecondsConValoresInvalidos` | La conversión de samples a segundos en sus bordes | samples y sample rate en cero o negativos | 0 |

### Latencia (`latency_edges_test.go`)

| Test | Qué prueba | Entrada | Salida esperada |
|---|---|---|---|
| `TestPercentileConPFueraDeRango` | El percentil tolera p fuera de rango | p de -10 a 150 sobre 5 muestras | el extremo correspondiente de la serie |
| `TestPercentileConUnSoloElemento` | El percentil de una serie de un elemento | una muestra | esa muestra |
| `TestVentanaVaciaNoDevuelveNaN` | Una ruta sin muestras no publica NaN | ventana vacía | todos los campos en cero |
| `TestLatenciaRechazaDuracionesNaN` | Una duración NaN no envenena el percentil | 5 ms y NaN | p50, p95 y mean sin NaN |
| `TestLatenciaRechazaDuracionesInfinitas` | Una duración infinita no envenena el máximo | 5 ms y +Inf | max y mean sin infinito |
| `TestLatenciaMaxMSNoEsElMaximoHistorico` | `max_ms` es el máximo histórico, no el de la ventana | 1000 ms y después 300 muestras menores | max 1000 |
| `TestLatenciaCountYPercentilesDescribenDistintasPoblaciones` | `count` acumula para siempre y los percentiles miran las últimas 256 | 356 muestras de 1 a 356 | count 356 y p95 344 |

### Middleware (`obs_edges_test.go`)

| Test | Qué prueba | Entrada | Salida esperada |
|---|---|---|---|
| `TestMiddlewareNoCuentaErrorCuandoElStatusRealEs200` | El recorder guarda el primer `WriteHeader` | `WriteHeader(200)` y después `WriteHeader(500)` | errors 0 |
| `TestMiddlewareRegistraLatenciaDeUnaRequestQuePaniquea` | Una request que paniquea igual se mide | handler que entra en panic | requests 1 y la ruta en la latencia con count 1 |
| `TestMiddlewareNoPierdeMilisegundosPorRequest` | La duración acumulada no pierde la fracción | 100 requests de 1,5 ms | la duración reportada sigue al promedio real |
| `TestMiddlewareCuentaElErrorCuandoElStatusEs500` | Un 500 cuenta como error | `WriteHeader(500)` | errors 1 |
| `TestMiddlewareRegistraEnRutasDistintasSinColapsarLas` | Dos rutas no comparten ventana | dos rutas, tres requests | dos entradas con sus conteos |
| `TestMiddlewareEtiquetaComoUnmatchedSinPatronDeMux` | Sin patrón de mux la etiqueta es `unmatched` | handler fuera de un `ServeMux` | la ruta `unmatched` |
| `TestLatenciaPublicadaNuncaEsNegativa` | Lo publicado nunca es una latencia negativa | 50 requests instantáneas | ningún campo negativo |

### Prometheus (`prometheus_edges_test.go`)

| Test | Qué prueba | Entrada | Salida esperada |
|---|---|---|---|
| `TestPrometheusEscapaCaracteresRarosEnLasEtiquetas` | Un tipo con comilla, barra y salto de línea no rompe el texto | tipo `a"b\c` + salto + `d` | la etiqueta escapada y una sola pareja de llaves por línea |
| `TestPrometheusNoPublicaRatioCeroParaTiposSinOperaciones` | Un tipo sin operaciones no publica ratio 0 | 0 s de audio en 5 s | sin serie `sonus_rtf_ratio{kind="tts"}` |
| `TestPrometheusPublicaLatenciaPorRutaOrdenada` | Las rutas salen ordenadas y con su conteo | dos rutas | las series ordenadas y el conteo por ruta |
| `TestPrometheusFormateaLosValoresSinNotacionCientifica` | Los valores no salen en notación científica | ratio 1e-9 | `sonus_rtf_ratio{kind="tts"} 0.000000001` |
| `TestPrometheusPublicaElContadorDeErrores` | El contador de errores sale en el texto | una request 500 | `sonus_http_errors_total 1` |

### Concurrencia (`obs_concurrency_test.go`)

| Test | Qué prueba | Entrada | Salida esperada |
|---|---|---|---|
| `TestSnapshotConcurrenteConRegistrosNoSeRompe` | El snapshot se puede leer mientras se registra | 8 writers y 4 readers | requests, count y mean correctos; con `-race`, sin carreras |
| `TestSetQueueSourceConcurrenteConSnapshot` | Registrar la fuente mientras se leen snapshots no deja la fuente a medio publicar | 4 goroutines registrando | capacity consistente |

## Qué NO está cubierto

- El RTF de los motores: `internal/auris/engine` y `internal/vox/engine` reportan a `obs`, pero
  cargan Whisper (1600 MB) o Kokoro para hacerlo. Con audio real el valor se verifica a mano
  (verificar).
- La latencia con tráfico real: los tests miden la agrupación por ruta, no la distribución de una
  carga sostenida.
- La fuente de cola real: el test de `internal/obs` usa un doble; el conteo sobre jobs reales está
  en `internal/jobs/queue_test.go`.
- El JSON del endpoint con valores no finitos: `obs` ya los descarta antes de publicar, así que
  `/v1/metrics` siempre serializa; no hay un test que injerte un NaN por HTTP.
