# sonus

Stack de voz local en Go sobre ONNX Runtime. Dos servicios, una imagen:

- **Auris**: audio → texto (ASR).
- **Vox**: texto → audio (TTS).

Comparte las bases `b3l0w-ort:*` con Argos. Los modelos viven en un volumen, no en la imagen.

## Estado

Stack de voz local con cuatro piezas: `voxd` (Kokoro ONNX + `misakid` como frontend de texto),
`aurisd` (Whisper ONNX offline), `streamd` (Kroko streaming con Silero VAD) y `sonus-mcp` (plano de
control por MCP). Auris corta el audio por voz cuando está el modelo VAD y en ventanas de 30 s
cuando no.

La calidad está medida, no supuesta: `werbench` calcula el WER sobre el corpus FLEURS de español
real y `/v1/metrics` expone RTF, latencia p50/p95 y profundidad de cola. Los números están en
[`docs/AUDIT.md`](docs/AUDIT.md).

## Desarrollo

```bash
go test ./...
go build ./cmd/...
```

Imagen local:

```bash
docker build --build-arg BASE_IMAGE=b3l0w-ort:cpu-test -t sonus:test .
docker run --rm sonus:test aurisctl version
```

## Compose

```bash
cp .env.example .env
docker compose up -d
```

Servicios:

| Servicio | URL | Función |
|---|---|---|
| auris | http://127.0.0.1:9101 | transcripción |
| vox | http://127.0.0.1:9102 | síntesis de voz |
| misakid | interno :9200 | frontend de texto para Kokoro |
| stream | http://127.0.0.1:9103 | ASR streaming por WebSocket |

### Volúmenes

Todo el estado vive bajo una sola raíz, `~/Services/sonus`:

| Host | Contenedor | Contenido |
|---|---|---|
| `~/Services/sonus/models` | `/models` | Modelos (Kokoro, Whisper, Kroko, VAD) |
| `~/Services/sonus/data` | `/data` | Journal de jobs, uploads |
| `~/Services/sonus/output` | `/output` | WAV generados |

La raíz se cambia con `SONUS_HOME` en `.env`; `SONUS_MODELS_DIR`, `SONUS_DATA_DIR` y
`SONUS_OUTPUT` pisan rutas individuales. Los CLIs muestran dónde quedó cada una:

```bash
voxctl paths
```

## Auris Stream

Componente separado para micrófono en vivo. No usa Whisper offline: usa un Zipformer2 transducer
entrenado para streaming.

```bash
streamctl models install kroko-es-64l
streamctl vad install
streamctl service load kroko-es-64l
streamctl stream audio.wav
```

`streamctl vad install` baja Silero VAD a `<models>/vad/silero_vad.onnx`. `streamd` lo detecta solo y
filtra silencio/ruido antes de alimentar el reconocedor. Si el archivo no existe, sigue sin VAD.

- `kroko-es-64l` es el default: más rápido, buena precisión.
- `kroko-es-128l` es la variante de mayor precisión; más cómputo por chunk.
- `streamctl stream archivo.wav` abre `ws://127.0.0.1:9103/v1/stream`, manda PCM16 16 kHz por chunks y
  muestra `partial`/`final`.
- `streamctl listen` captura del micrófono con `parec`/`arecord`, aplica un gate de energía y manda
  sólo voz; corta al detectar `--silence-ms` de silencio. El micrófono vive en el host, no en el
  contenedor. En esta máquina el input ALSA es `plughw:0,0`:
  `streamctl listen --backend arecord --device plughw:0,0 --seconds 20`.
- `streamd` usa Silero VAD del lado del servidor si existe `<models>/vad/silero_vad.onnx`; filtra
  ruido y precarga 200 ms antes del inicio de voz.
- El plugin de Hermes Desktop `integrations/hermes-desktop/sonus-read/` consume `message.delta` y
  manda cada frase a `/v1/speech/stream`; ver su README.

Protocolo WebSocket:

```text
cliente → servidor: frames binarios PCM16 LE, 16 kHz, mono
servidor → cliente: {"type":"partial","text":"..."}
                    {"type":"final","text":"..."}
cliente → servidor: texto "done" para cerrar la utterance
```

Catálogo propio en `internal/stream/catalog`; no comparte IDs ni archivos con Auris/Whisper.

## Sintetizar voz

```bash
voxctl speak "Hola, esto es una prueba." --out hola.wav
voxctl speak "Hello, this is a test." --out hello.wav
voxctl speak "Hola" --lang en --out forzado.wav
voxctl speak "texto largo" --file texto.txt --out texto.wav
voxctl speak "texto largo" --async
voxctl jobs wait <job_id>
voxctl speak "texto" --stream > audio.pcm
ffplay -f s16le -ar 24000 -ac 1 audio.pcm
```

`--stream` devuelve PCM16 mono a 24 kHz por HTTP (`/v1/speech/stream`), y empieza a escribir audio
cuando termina el primer fragmento. No espera a sintetizar todo el texto.

`--lang` es `auto` por defecto: `voxd` detecta español o inglés en el texto y elige la voz del preset.
`--voice` permite forzar una voz concreta. `--async` devuelve un job y el WAV queda en
`~/Services/sonus/output/tts-*.wav` (o el directorio configurado).

`voxd` usa Kokoro; `misakid` convierte el texto a fonemas con el frontend oficial de Kokoro
(misaki; para español, `misaki.espeak` con espeak-ng; para inglés, `misaki.en`). El texto se divide
en fragmentos de `max_chars` (400 por defecto), se detecta el idioma de cada fragmento y los WAV se
concatenan en uno solo a 24 kHz, 16 bit, mono.

Voces Kokoro incluidas en el preset: `em_santa` (es, sid 53), `ef_dora` (es, sid 28),
`em_alex` (es, sid 29), `af_heart` (en-US, sid 3), `am_puck` (en-US, sid 18).

## Transcribir audio

```bash
aurisctl models install whisper-turbo-onnx
aurisctl service load whisper-turbo-onnx
aurisctl transcribe audio.wav
aurisctl transcribe audio.wav --out transcripciones
aurisctl transcribe audio.mp3
aurisctl transcribe audio.wav --async
aurisctl jobs wait <job_id>
```

La entrada puede ser WAV, MP3 u OGG: `aurisctl` convierte a WAV mono 16 kHz con ffmpeg antes de
subirlo. El servidor devuelve `{text, lang}`. Si encuentra el modelo Silero VAD en
`<models>/vad/silero_vad.onnx`, corta el audio por voz y transcribe cada tramo por separado; sin
ese archivo sigue cortando en bloques de 30 segundos. El detector se puede forzar con
`aurisd --vad-model RUTA` o la variable `SONUS_VAD_MODEL`.

## Diagnóstico y métricas

```bash
curl -sS http://127.0.0.1:9102/v1/doctor
curl -sS http://127.0.0.1:9102/v1/metrics
curl -sS http://127.0.0.1:9102/v1/metrics/prometheus
curl -sS http://127.0.0.1:9101/v1/doctor
curl -sS http://127.0.0.1:9101/v1/metrics
curl -sS http://127.0.0.1:9101/v1/metrics/prometheus
```

`doctor` muestra estado del modelo, espacio libre, RAM disponible y, en Vox, salud de `misakid`.
`metrics` cuenta requests, errores y duración acumulada, y además mide calidad: latencia p50/p95 por
ruta, RTF (tiempo de audio sobre tiempo de procesamiento) y profundidad de la cola de jobs.
`metrics/prometheus` devuelve lo mismo en formato Prometheus.

## Jobs y MCP

Las operaciones largas se pueden encolar:

```bash
voxctl speak "texto largo" --async
aurisctl transcribe audio.wav --async
voxctl jobs list
voxctl jobs status <id>
voxctl jobs wait <id>
voxctl jobs retry <id>
```

El journal se guarda en `~/Services/sonus/data/jobs.json`. Al reiniciar, los jobs que estaban
corriendo quedan `failed` con `interrumpido por reinicio`; `jobs retry` los vuelve a encolar si el
payload sigue disponible. Para ASR, el WAV original tiene que seguir en disco.

`sonus-mcp` expone ambos servicios por MCP Streamable HTTP:

```bash
sonus-mcp --addr 127.0.0.1:9201
```

Tools: `vox_speak`, `vox_status`, `vox_doctor`, `vox_models`, `vox_jobs`, `vox_job`, `vox_load`,
`vox_unload`, y los equivalentes `auris_*` y `stream_*`. `--read-only` oculta las tools de escritura.
Configuración y contrato completo en [`docs/MCP.md`](docs/MCP.md).

## Evaluación de WER

`werbench` transcribe un corpus con transcripción de referencia y calcula la tasa de error de
palabra, por par y agregada:

```bash
scripts/fetch-wer-corpus.sh --split validation    # corpus FLEURS es_419, CC BY 4.0
werbench run ~/Services/sonus/models/wer/fleurs-es_419 --backend both
```

El corpus es [FLEURS](https://github.com/google-research/fleurs) (`google/fleurs`, config `es_419`),
el contra el que se reportan los WER por idioma de Whisper. Vive en el volumen de modelos, no en el
repo, y su licencia queda anotada junto al audio.

Los dos backends se comparan con la misma métrica sobre el mismo corpus: `streamd` con Kroko
(streaming, con Silero VAD del lado del servidor) y `aurisd` con Whisper (offline). El WER medido
del `kroko-es-64L` y del `whisper-small-onnx` sobre el mismo corpus está en
[`docs/AUDIT.md`](docs/AUDIT.md).

## Config

```bash
voxctl config get defaults.tts
voxctl config set defaults.tts kokoro-82m-onnx
voxctl config reset defaults.tts
aurisctl config get defaults.asr
```

Claves: `variant`, `paths.*`, `defaults.asr`, `defaults.tts`, `services.phonemizer`.

## Ciclo de vida del modelo

Cada servicio mantiene **un solo modelo residente**:

```bash
voxctl service status
voxctl service load kokoro-82m-onnx
voxctl service unload
```

`unload` cierra el modelo y llama `debug.FreeOSMemory`; el contenedor, el HTTP y el MCP (cuando esté)
siguen vivos. No hace falta apagar Docker para liberar RAM.

`models use <id>` solo cambia el default y exige que el modelo esté instalado. Para aplicarlo:

```bash
voxctl models install kokoro-82m-onnx
voxctl models use kokoro-82m-onnx
voxctl service load kokoro-82m-onnx
```

## Estados de descarga

```bash
voxctl models list
ID               TIER      DEFAULT  STATE     EXTRA
kokoro-82m-onnx  balanced  *        ready     5 voices
piper-es-onnx    fast               missing   2 voices
```

- `missing`: no está en el volumen.
- `downloading 42%`: descarga en curso; el porcentaje queda en `.state.json` si se corta.
- `ready`: instalado y verificado.
- `failed`: error; `models install --force` reintenta.

`models install` descarga con progreso (`%` y MB), verifica **SHA-256** cuando el catálogo lo tiene,
extrae el `.tar.bz2` y escribe `.installed.json`. Antes de descargar chequea espacio libre en el
volumen. `models remove` borra el modelo. `service load` rechaza un modelo que no esté `ready` y
verifica RAM disponible contra el presupuesto del modelo.

`voxd --preload` y `aurisd --preload` cargan el default al arrancar. `unload` cierra el modelo,
libera memoria de Go y llama `malloc_trim` para devolver arenas de glibc al SO.

## Modelos

Catálogos separados, como Argos:

- **Auris** (`aurisctl models`): solo ASR.
  ```text
  whisper-turbo-onnx   balanced  *
  whisper-small-onnx   fast
  ```
- **Vox** (`voxctl models`): solo TTS y sus voces.
  ```text
  kokoro-82m-onnx   balanced  *  5 voces
  piper-es-onnx     fast          2 voces
  ```

`models use <id>` cambia el default y lo guarda en `~/.config/sonus/config.yaml`; el servicio lo
carga al reiniciar. Los modelos no están en la imagen: van al volumen y se gestionan por CLI.

Kokoro es el default de Vox; incluye voces españolas (`ef_dora`, `em_alex`, `em_santa`). Piper queda
como fallback liviano.

## Plan

Ver [`docs/PLAN.md`](docs/PLAN.md) y la auditoría de gaps en [`docs/AUDIT.md`](docs/AUDIT.md).
