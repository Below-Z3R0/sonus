# obs

## Qué es y por qué existe

`obs` responde una pregunta que los contadores de requests no responden: ¿el stack de voz está
rápido o sólo activo? Antes sólo se sabía cuántas requests entraron y cuánto tardaron en total; con
eso no se puede afirmar nada sobre la calidad del servicio. Este módulo expone latencia p50/p95 por
ruta, RTF (tiempo de audio sobre tiempo de procesamiento) y profundidad de cola, en JSON y en texto
Prometheus, para poder decidir con datos si el mutex del motor serializa de más.

Documentos relacionados: `bugs.md` (riesgos conocidos) y `tests.md` (qué prueba cada test).

## Qué NO hace

- No decide el pool ni el límite de cola del motor: mide y reporta; la decisión es del padre.
- No cambia el mutex de `Engine.Speak` ni de `Engine.Transcribe`.
- No persiste las métricas: al reiniciar el daemon el registro arranca de cero.
- No mide calidad de audio ni WER: sólo tiempos y colas.
- No reemplaza a `internal/jobs`: sólo lee la profundidad que ese módulo expone.

## Features

### Latencia por ruta

- **Entrada:** cada request que atraviesa `obs.Middleware`.
- **Salida:** `latency.routes[<patrón del mux>]` con `count`, `p50_ms`, `p95_ms`, `max_ms` y
  `mean_ms`. El patrón es el del mux (`/v1/speech`, `/v1/jobs/{id}`), no el path crudo.
- **Errores:** ninguno; las requests sin patrón se agrupan en la ruta `unmatched`. Las duraciones no
  finitas o negativas se descartan: NaN e Inf no son JSON válidos y romperían el marshal de todo
  `/v1/metrics`.

### RTF

- **Entrada:** `RecordRTF(kind, audioSeconds, processingSeconds)`, llamado por los motores, que son
  los que saben cuánto audio procesaron y cuánto tardaron.
- **Salida:** `rtf.overall` y `rtf.by_kind[<tts|asr>]` con `count`, `mean`, `min`, `max`,
  `aggregate`, `audio_seconds_total` y `processing_seconds_total`.
- **Errores:** ninguno; una operación con audio o procesamiento no positivo o no finito se ignora, y
  un tipo sin operaciones no aparece en `by_kind`.

### Profundidad de cola

- **Entrada:** la fuente registrada con `SetQueueSource`.
- **Salida:** `jobs` con `depth` (jobs no terminados), `queued`, `running` y `capacity`.
- **Errores:** sin fuente registrada devuelve ceros en vez de fallar. `SetQueueSource(nil)`
  desregistra la fuente anterior; una fuente con nil tipado se lee como fuente ausente.

### Prometheus

- **Entrada:** el estado del registro global.
- **Salida:** texto Prometheus (`text/plain; version=0.0.4`) en `/v1/metrics/prometheus`.
- **Errores:** ninguno.

## Cómo lo consume otro módulo

```go
// firma exacta
func RecordRTF(kind string, audioSeconds, processingSeconds float64)
func SetQueueSource(src QueueSource)
func Snapshot() map[string]any
func Prometheus() string
```

- `RecordRTF` la llama el motor después de procesar: recibe segundos de audio y segundos de
  procesamiento, y no devuelve nada.
- `SetQueueSource` la llama quien arma el daemon, con algo que implemente `QueueSource`
  (`QueuedJobs`, `RunningJobs`, `JobCapacity`); `*jobs.Manager` ya lo cumple.
- `Snapshot` devuelve el mapa que se publica en `/v1/metrics`; conserva `requests`, `errors` y
  `duration_ms` y agrega `latency`, `rtf` y `jobs`.
- `Prometheus` devuelve el mismo estado en texto Prometheus.
- Estado propio: ninguno en disco; todo vive en memoria en el proceso del daemon.

## Archivos

| Archivo | Líneas | Qué hace | Expone | Depende de |
|---|---|---|---|---|
| `obs.go` | 104 | Contadores globales, middleware HTTP y estado agregado | `Stats`, `Default`, `State`, `Middleware`, `Current`, `Snapshot` | — |
| `latency.go` | 140 | Ventana deslizante por ruta y percentiles nearest-rank | `LatencyStats`, `LatencyReport`, `LatencyWindowSize` | — |
| `rtf.go` | 164 | Acumulación de RTF global y por tipo de operación | `RTFStats`, `RTFReport`, `RecordRTF`, `RTF`, `AudioSeconds` | — |
| `queue.go` | 70 | Puerto de profundidad de cola y su lectura | `QueueStats`, `QueueSource`, `SetQueueSource` | — |
| `prometheus.go` | 81 | Render del estado en texto Prometheus | `Prometheus` | — |
| `finite.go` | 18 | Guardas de valores finitos para el JSON | — | — |

## Decisiones

### Percentiles sobre una ventana deslizante de 256 muestras

- **Por qué:** el percentil se calcula exacto sobre las últimas 256 duraciones de cada ruta, sin
  muestreo ni aproximación por bordes; con un histograma de bordes fijos el p95 dependería del ancho
  del borde y con un reservoir el resultado cambiaría en cada corrida.
- **Alternativa descartada:** histograma de bordes fijos (más barato, pero el p95 sale redondeado) y
  reservoir aleatorio (barato, pero no reproducible para testear).
- **Costo:** 256 muestras por ruta en memoria; los percentiles no son históricos, son de la ventana.
  `count`, `max_ms` y `mean_ms` sí son históricos: describen todas las requests de la ruta.

### Los valores no finitos no se publican

- **Por qué:** NaN e Inf no son JSON válidos, así que `encoding/json` falla al marsharlos y un solo
  valor así rompe el `/v1/metrics` entero, no sólo una métrica. Por eso las guardas están en la
  entrada (la duración, el audio y el procesamiento se descartan si no son finitos) y no sólo en la
  salida.
- **Alternativa descartada:** sanear sólo al publicar, que deja el valor corrupto acumulado en el
  registro y vuelve a contaminar cada snapshot posterior.
- **Costo:** un NaN entrante se pierde en silencio en vez de verse como métrica rare; se ve en los
  logs del motor, no en `/v1/metrics`.

### La ruta es el patrón del mux, no el path crudo

- **Por qué:** `r.Pattern` devuelve `/v1/jobs/{id}` en vez de `/v1/jobs/1739-ab`, así el número de
  rutas registradas no crece con los ids y las métricas siguen siendo agrupables.
- **Alternativa descartada:** usar `r.URL.Path`, que dispersa cada request en una ruta distinta.
- **Costo:** las requests que no matchean ninguna ruta quedan en `unmatched`.

### El RTF se calcula en el motor y se agrega acá

- **Por qué:** sólo el motor sabe cuántos segundos de audio procesó y cuántos tardó; `obs` sólo
  acumula. La lógica de latencia queda en un solo lugar.
- **Alternativa descartada:** calcular el RTF en `obs` a partir de la duración del request, que no
  distingue audio de cómputo.
- **Costo:** los motores dependen de `obs` para reportar.

### El tiempo de procesamiento excluye la espera del mutex

- **Por qué:** el RTF mide la velocidad del cómputo, no el tiempo en cola. La espera por el mutex del
  motor ya aparece en la latencia p95 de la ruta, que es donde tiene que verse.
- **Alternativa descartada:** medir de punta a punta, que mezcla cola y cómputo y hace el RTF
  ininterpretable.
- **Costo:** el RTF no refleja la serialización; para eso están la latencia y la profundidad de cola.

### La profundidad de cola son los jobs no terminados

- **Por qué:** `internal/jobs` no tiene worker pool: cada job corre en su goroutine y la
  serialización real ocurre en el mutex del motor. Por eso `depth` cuenta `queued` más `running`:
  un job en ejecución puede estar esperando el motor.
- **Alternativa descartada:** contar sólo `queued`, que es casi siempre cero porque el estado cambia
  a `running` en microsegundos.
- **Costo:** `depth` mezcla los que esperan turno con los que esperan el motor.

### Prometheus en un endpoint aparte

- **Por qué:** `/v1/metrics` es JSON y lo consumen el MCP y los CLI; cambiar su formato los rompe.
  `/v1/metrics/prometheus` es opt-in y no toca el JSON.
- **Alternativa descartada:** agregar el formato Prometheus dentro del JSON existente, o cambiar el
  content type de `/v1/metrics`.
- **Costo:** dos endpoints que leer en lugar de uno.
