# werbench

## Qué es y por qué existe

Mide el WER de un corpus de audio con transcripción contra un daemon de ASR real, y reporta el WER
por par además del agregado. Sin el detalle por par, un promedio esconde el audio que se rompió: el
WER de un corpus puede ser bueno con la mitad de los audios vacíos.

Es la herramienta que convierte la decisión de promover `kroko-es-128L` de una intuición a un número,
y la que permite comparar los dos caminos de ASR (streaming y offline) con la misma métrica.

## Qué NO hace

- No calcula el WER: eso vive en `internal/wer`. Este comando orquesta.
- No baja el corpus: `scripts/fetch-wer-corpus.sh` lo deja en el volumen de modelos.
- No carga modelos: consume daemons ya levantados (`streamd`, `aurisd`) por HTTP o WebSocket.
- No reescribe la referencia ni corrige mayúsculas: normaliza antes de comparar, y nada más.

## Features

### `werbench run <dir>`

- **Entrada:** un directorio con el layout del corpus: `transcripts.tsv` (`id<TAB>referencia`) y
  `audio/<id>.wav` (PCM16 mono 16 kHz).
- **Salida:** por stdout, el WER de cada par (sub, del, ins, palabras de referencia) y el agregado
  (`wer=` micro, `macro=` promedio de tasas); con `--json FILE`, además el detalle completo en JSON.
- **Errores:** si falta el manifiesto, si una línea del manifiesto no tiene `id<TAB>referencia`, si
  falta el WAV de un par, si el directorio no tiene pares, o si el corpus no tiene entradas. Un par
  que falla al transcribirse no corta la corrida: se cuenta en `failed` y sigue.

### Flags

| Flag | Default | Qué hace |
|---|---|---|
| `--backend` | `stream` | `stream`, `auris` o `both` (en ese orden) |
| `--stream-url` | `SONUS_STREAM_URL` o `http://127.0.0.1:9103` | Base URL de `streamd` |
| `--auris-url` | `SONUS_ASR_URL` o `http://127.0.0.1:9101` | Base URL de `aurisd` |
| `--limit N` | 0 (todos) | Máximo de pares a evaluar |
| `--timeout DUR` | `2m` | Timeout por par |
| `--json FILE` | — | Dónde escribir el detalle en JSON |

## Cómo lo consume otro módulo

Es un comando, no una biblioteca: no hay API pública. El JSON que escribe es la salida estable para
comparar corridas:

```json
{
  "backend": "stream",
  "total": {"substitutions": 0, "deletions": 0, "insertions": 0, "ref_words": 0, "hyp_words": 0},
  "macro_wer": 0.0,
  "pairs": [{"id": "...", "stats": {}, "hypothesis": "...", "error": "..."}],
  "failed": 0
}
```

- `total` son los conteos sumados: su WER es el número micro, ponderado por palabras de referencia.
- `macro_wer` es el promedio de las tasas por par.
- `pairs[].error` viene vacío si el par se transcribió bien.

No tiene estado propio: lee el directorio del corpus y habla con los daemons.

## Archivos

| Archivo | Líneas | Qué hace | Expone | Depende de |
|---|---|---|---|---|
| `main.go` | 312 | Parsea los flags, carga el corpus, corre la tanda e imprime el reporte | — | `internal/wer`, `internal/cliutil` |
| `transcribe.go` | 193 | Los dos transcriber: multipart HTTP contra `aurisd` y WebSocket contra `streamd` | — | `github.com/coder/websocket` |
| `main_test.go` | 260 | Tests del corpus, la corrida, los transcriber y el parseo de flags | — | `internal/wer` |

## Decisiones

### Los flags se separan a mano, no con el paquete `flag` solo

- **Por qué:** el `flag` de Go corta el parseo en el primer posicional, y el uso documentado pone el
  directorio antes que los flags (`werbench run <dir> --backend both`).
- **Alternativa descartada:** cambiar el uso a `werbench run --backend both <dir>`; obliga a quien ya
  conoce el orden natural de los CLIs a recordarlo.
- **Costo:** la lista de flags con valor hay que mantenerla en un solo lugar (`parseRunArgs`).

### `streamd` y `aurisd` se tratan igual, con una interfaz

- **Por qué:** el comando orchestra; cada camino de ASR es un `transcriber`. La comparación entre
  ambos es justa porque comparten el cálculo del WER y el mismo corpus.
- **Alternativa descartada:** dos subcomandos (`werbench stream` y `werbench auris`). Duplica el
  parseo y obliga a dos corridas para comparar.
- **Costo:** `--backend both` corre las dos tandas en secuencia sobre el mismo corpus.

### El timeout es por par, no por corrida

- **Por qué:** un audio colgado no debe tumbar la tanda de 408 pares; se cuenta como fallo y sigue.
- **Alternativa descartada:** un timeout global. Un par lento acota el resto del resultado sin
  explicación.
- **Costo:** con `--timeout` muy bajo, todos los pares fallan y el WER agregado sale vacío en vez de
  con error.

### El WER micro es el número de referencia; el macro va aparte

- **Por qué:** el micro pondera por palabras de referencia, que es la definición estándar de WER y la
  comparable con los números publicados de FLEURS.
- **Alternativa descartada:** reportar sólo el macro, o sólo el micro. El macro sirve para ver la
  dispersión entre pares cortos y largos; el micro es el que se cita.
- **Costo:** dos números en la salida, y hay que saber cuál se cita (lo dice `docs/AUDIT.md`).
