# Bugs y refactors — obs

## MEDIO — La profundidad de cola no separa la espera del motor del cómputo

**Dónde:** `internal/jobs/jobs.go:114` (`QueuedJobs`, `RunningJobs`)
**Qué se rompe:** un job en estado `running` puede estar esperando el mutex del motor o decodificando;
el snapshot no distingue los dos casos.
**Cómo se reproduce:** encolar dos transcripciones largas y mirar `jobs` en `/v1/metrics`: las dos
figuran como `running` aunque sólo una esté decodificando.
**Impacto:** la profundidad parece más alta de lo que es; el número real de jobs esperando el motor
no está medido.
**Fix propuesto:** si el padre decide pool o límite de cola, agregar al motor un contador de esperas
y exponerlo como una fuente de cola aparte.

---

## MEDIO — Los percentiles son de la ventana, no del histórico

**Dónde:** `internal/obs/latency.go:16` (`LatencyWindowSize`)
**Qué se rompe:** con poco tráfico, el p95 de una ruta se calcula sobre las últimas 256 requests y
cambia con cada request nueva.
**Cómo se reproduce:** pedir `/v1/metrics` dos veces con un minuto de diferencia en una ruta con diez
requests.
**Impacto:** comparar p95 de dos rutas con volúmenes distintos no es apples to apples.
**Fix propuesto:** si el padre lo necesita, agregar un contador acumulado por bucket de tiempo para
promediar.

---

## BAJO — `/v1/metrics` se cuenta a sí misma

**Dónde:** `internal/obs/obs.go:38` (`Middleware`)
**Qué se rompe:** la request que pide las métricas entra en la latencia de la ruta `/v1/metrics` con
el costo del snapshot incluido.
**Cómo se reproduce:** pedir `/v1/metrics` y ver `latency.routes["/v1/metrics"]`.
**Impacto:** ruido menor en una ruta que casi nadie consulta.
**Fix propuesto:** ninguno; el ruido es de una sola ruta y no altera las de voz.

---

## BAJO — Prometheus sale del registro global, no del snapshot inyectado

**Dónde:** `internal/api/api.go:36` (`RegisterMetrics`)
**Qué se rompe:** `/v1/metrics` usa el `snapshot` inyectado y `/v1/metrics/prometheus` usa el
registro global de `obs`. Hoy los dos son lo mismo porque los daemons inyectan `obs.Snapshot`, pero
si alguien inyecta otro snapshot los dos endpoints divergen.
**Cómo se reproduce:** registrar `RegisterMetrics(mux, otraSnapshot)` y comparar ambas salidas.
**Impacto:** bajo mientras nadie inyecte otro snapshot.
**Fix propuesto:** (verificar) si aparece un segundo snapshot, pasar también la fuente de Prometheus
por parámetro.

---

## Resueltos

### El RTF propagaba NaN e Infinito

- **Causa:** `RTF` sólo comparaba `<= 0`; con `audioSeconds = NaN` la comparación da false y la
  división devolvía NaN. Con `Inf/Inf` devolvía NaN también.
- **Impacto:** grave. NaN e Inf no son JSON válidos, así que `encoding/json` fallaba al marsharlos y
  un solo valor así rompía el `/v1/metrics` entero, no sólo una métrica.
- **Fix:** `RTF` rechaza las entradas no finitas y devuelve 0, que el acumulador ya descarta; el
  resumen aplica `finiteOrZero` a cada campo flotante.
- **Commit:** `5805a3d` (`internal/obs/rtf.go`, `internal/obs/finite.go`).
- **Test que lo cubre:** `TestRTFRechazaNaN`, `TestRTFRechazaInfinito`.

### `by_kind` exponía tipos sin operaciones

- **Causa:** `(*rtfStore).record` creaba la entrada en `s.byKind[kind]` antes de que `acc.add()`
  decidiera si la operación era válida; `add` descarta las que dan ratio <= 0.
- **Impacto:** el snapshot publicaba un tipo con `count` 0 y el texto Prometheus publicaba un ratio
  0, que Prometheus lee como una velocidad infinita.
- **Fix:** la entrada se crea sólo cuando la operación es válida; el snapshot además saltea los
  acumuladores vacíos.
- **Commit:** `5805a3d` (`internal/obs/rtf.go`).
- **Test que lo cubre:** `TestRTFNoExponeTiposSinOperaciones`,
  `TestPrometheusNoPublicaRatioCeroParaTiposSinOperaciones`.

### `SetQueueSource(nil)` no desregistraba la fuente anterior

- **Causa:** `SetQueueSource` con `src == nil` era un no-op silencioso: la fuente anterior seguía
  viva y no había forma pública de desregistrarla.
- **Impacto:** medio. El daemon no puede soltar la fuente de cola; el snapshot seguía reportando la
  profundidad de un registro que ya no le pertenece.
- **Fix:** `SetQueueSource(nil)` limpia el registro; `SetQueueSource` con una fuente nueva la
  reemplaza.
- **Commit:** `e61c060` (`internal/obs/queue.go`).
- **Test que lo cubre:** `TestSetQueueSourceNilDesregistraLaFuente`,
  `TestSetQueueSourceReemplazaLaFuenteAnterior`.

### La cola entraba en panic con una fuente de nil tipado

- **Causa:** `queueSnapshot` chequeaba `holder.src == nil`, que sólo detecta la interfaz nil. Un
  `(*edgeQueuePtr)(nil)` guardado en la interfaz no es nil para `==`: el chequeo pasaba y la llamada
  al método entraba en panic por receptor nil.
- **Impacto:** alto. Una request a `/v1/metrics` con esa fuente registrada tumba el daemon.
- **Fix:** la lectura (`queueSnapshot`) detecta la fuente con nil tipado con `reflect` y devuelve
  ceros. La guarda está en los Reads, no es un `recover` genérico.
- **Commit:** `e61c060` (`internal/obs/queue.go`).
- **Test que lo cubre:** `TestColaConNilTipadoNoRevienta`.

### La latencia aceptaba duraciones NaN e infinitas

- **Causa:** `window.add` guardaba cualquier valor; una duración NaN envenenaba el percentil y el
  promedio de la ruta para siempre.
- **Impacto:** grave por la misma vía que el RTF: un NaN rompe el marshal de todo `/v1/metrics`.
- **Fix:** la ventana descarta las duraciones no finitas y negativas.
- **Commit:** `cfd19c6` (`internal/obs/latency.go`).
- **Test que lo cubre:** `TestLatenciaRechazaDuracionesNaN`,
  `TestLatenciaRechazaDuracionesInfinitas`.

### `max_ms` era el máximo de la ventana y no el histórico

- **Causa:** `count` acumulaba para siempre pero `max_ms` y `mean_ms` se calculaban sobre la
  ventana; el peor retardo observado desaparecía del snapshot.
- **Impacto:** medio. El p95 de una ruta con más de 256 requests no era comparable con el de otra.
- **Fix:** `count`, `max_ms` y `mean_ms` describen todas las requests de la ruta; `p50_ms` y `p95_ms`
  siguen saliendo de la ventana de 256 muestras.
- **Commit:** `cfd19c6` (`internal/obs/latency.go`).
- **Test que lo cubre:** `TestLatenciaMaxMSNoEsElMaximoHistorico`,
  `TestLatenciaCountYPercentilesDescribenDistintasPoblaciones`.

### El recorder contaba el último `WriteHeader`

- **Causa:** `statusRecorder.WriteHeader` guardaba el último status; `net/http` ignora la segunda
  llamada, así que una respuesta 200 con un `WriteHeader(500)` después contaba un error que no
  ocurrió.
- **Impacto:** medio. El contador de errores miente sobre las requests que escriben el header dos
  veces.
- **Fix:** el recorder guarda el primer status, el único que `net/http` honra.
- **Commit:** `e8716c5` (`internal/obs/obs.go`).
- **Test que lo cubre:** `TestMiddlewareNoCuentaErrorCuandoElStatusRealEs200`,
  `TestMiddlewareCuentaElErrorCuandoElStatusEs500`.

### Una request que paniquea no aparecía en la latencia

- **Causa:** el middleware sacaba las métricas después de `next.ServeHTTP`; un panic salía antes y la
  request no quedaba contada en ninguna métrica.
- **Impacto:** medio. Un panic es una de las señales más importantes y el registro la borraba.
- **Fix:** el middleware registra la latencia y la duración en un `defer`, así la métrica sale
  aunque el handler entre en panic. El panic sigue propagándose.
- **Commit:** `e8716c5` (`internal/obs/obs.go`).
- **Test que lo cubre:** `TestMiddlewareRegistraLatenciaDeUnaRequestQuePaniquea`.

### `duration_ms` perdía la fracción de cada request

- **Causa:** `Default.DurationMS` sumaba `elapsed.Milliseconds()`, que trunca cada request a
  milisegundos enteros; el total acumulado perdía hasta 1 ms por request.
- **Impacto:** bajo. La duración acumulada por debajo del segundo se subestimaba de forma
  acumulativa.
- **Fix:** el acumulador guarda microsegundos (`DurationMicros`) y el snapshot publica los
  milisegundos con fracción.
- **Commit:** `e8716c5` (`internal/obs/obs.go`).
- **Test que lo cubre:** `TestMiddlewareNoPierdeMilisegundosPorRequest`.

### El reset de los registros era una carrera de datos

- **Causa:** los helpers de test reemplazaban el puntero global `latency` mientras una request en
  vuelo lo leía.
- **Impacto:** sólo en tests, pero `-race` lo reportaba como carrera de datos real.
- **Fix:** `routes.reset` y `rtfStore.reset` vacían el registro con el mutex tomado en vez de
  reemplazar el global.
- **Commit:** `e8716c5` (`internal/obs/latency.go`, `internal/obs/rtf.go`).
- **Test que lo cubre:** `go test ./internal/obs/ -race -count=1`.
