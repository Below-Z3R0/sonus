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

### Las métricas de calidad no existían

- **Causa:** `/v1/metrics` era sólo un contador de requests, errores y duración acumulada.
- **Comportamiento anterior:** no había forma de saber si el stack era rápido ni cuánto serializaba
  el mutex del motor.
- **Comportamiento nuevo:** latencia p50/p95 por ruta, RTF por tipo de operación y profundidad de
  cola, en JSON y en texto Prometheus.
- **Fix:** `internal/obs` (latencia, RTF, cola, Prometheus), `internal/jobs` (conteo por estado),
  `internal/api` (endpoint Prometheus y registro de la fuente de cola) y los dos motores (RTF).
- **Test que lo cubre:** `internal/obs/obs_test.go`, `internal/jobs/queue_test.go`,
  `internal/api/metrics_test.go`.
