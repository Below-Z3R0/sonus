# Tests — werbench

## Cómo correrlos

```bash
go test ./cmd/werbench/ -v
```

Ninguno de los tests toca la red real: los transcriber se prueban contra un `httptest.Server` local
o contra un transcriber falso. La corrida real contra `streamd` y `aurisd` se hace con el corpus de
FLEURS y queda registrada en `docs/AUDIT.md`.

## Casos

| Test | Qué prueba | Entrada | Salida esperada |
|---|---|---|---|
| `TestLoadCorpus` | La carga del manifiesto: salta el encabezado, parte por tabulador y arma el par con su WAV | Manifiesto de 2 líneas en un directorio temporal | 2 pares, ids `a` y `b`, referencia `"Hola, esto es una prueba"` |
| `TestLoadCorpusMissingAudio` | Un par sin WAV en disco es un error, no un par vacío | Manifiesto con 1 línea, sin `audio/a.wav` | Error |
| `TestBenchReportsPerPairAndAggregate` | La corrida reporta WER por par y el agregado con conteos sumados | 2 pares, transcriber que devuelve siempre la referencia del par `a` | Par `a` con 0 errores, par `b` con 5 sustituciones, 10 palabras de referencia, tasa 0.5 |
| `TestBenchCountsFailures` | Un par que falla al transcribirse se cuenta como fallo y no aporta palabras | 2 pares, transcriber que siempre falla | `failed = 2`, ninguna palabra contada |
| `TestAurisTranscriberEndToEnd` | El camino HTTP contra `aurisd`: manda multipart con el campo `audio` y lee `{text, lang}` | `httptest.Server` que valida el multipart y devuelve `{"text": "...", "lang": "es"}` | Texto devuelto y el daemon recibió el campo `audio` |
| `TestAurisTranscriberReportsHTTPErrors` | Un status no-2xx se reporta como error con el status en el mensaje | `httptest.Server` que responde 400 | Error que contiene `400` |
| `TestReadWAVPCM16` | El lector de WAV devuelve el bloque PCM16 del fixture real | `../../testdata/stream-es.wav` | Bytes pares y no vacíos |
| `TestReadWAVPCM16RejectsFloat` | Un WAV float32 se rechaza: el streamd espera PCM16 | WAV RIFF con `fmt` de formato 3 | Error |
| `TestWERScoreMatchesPackage` | El comando y el paquete `internal/wer` calculan lo mismo | `"Hola, esto es una"` vs `"hola esto es una prueba"` | 1 inserción |
| `TestParseRunArgsAcceptsFlagsAfterPositional` | Los flags que van después del directorio se parsean (el bug que motivó `SplitFlags`) | `["/corpus", "--backend", "both", "--limit", "7", "--timeout", "30s"]` | dir `/corpus`, backend `both`, limit 7, timeout 30s |
| `TestParseRunArgsRequiresOnePositional` | Se exige exactamente un directorio | `[]` y `["/a", "/b"]` | Error en ambos casos |

## Qué NO está cubierto

- El camino WebSocket contra `streamd`: `streamTranscriber` no tiene test propio. El servidor real
  tiene un test de integración propio (`cmd/streamd`, gateado por `SONUS_STREAM_LIVE`), pero
  `werbench` contra `streamd` no está automatizado.
- El parseo del JSON de `streamd` (`{"type":"partial|final","text":...}`): no hay test que fije qué
  mensajes se acumulan ni cómo se unen los `final`.
- El camino de escritura del JSON de salida: `writeJSON` no tiene test; se comprobó a mano sobre el
  archivo que produjo la corrida real.
- La lectura del parquet y la extracción del corpus: viven en el script, que depende de `pyarrow`
  y de red. No hay test unitario; la verificación es la corrida real del script.
- El comportamiento con un manifiesto muy grande: `loadCorpus` carga todo en memoria, y no hay test
  que mida el costo con los 408 pares reales.
