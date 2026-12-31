# Sonus MCP

`sonus-mcp` expone los daemons residentes, no los CLIs. No carga modelos, no abre archivos y no
duplica el pipeline: cada tool hace HTTP contra `voxd`, `aurisd` o `streamd`.

```text
Hermes / cliente MCP
        ↓ Streamable HTTP :9201/mcp
sonus-mcp
   ├── http://vox:9102
   ├── http://auris:9101
   └── http://stream:9103
```

## Arranque

```bash
sonus-mcp --addr 127.0.0.1:9201 \
  --vox http://127.0.0.1:9102 \
  --auris http://127.0.0.1:9101
```

En Compose, el servicio `mcp` ya apunta a `vox:9102`, `auris:9101` y `stream:9103`.

## Configuración en Hermes

```yaml
mcp_servers:
  sonus:
    url: http://127.0.0.1:9201/mcp
    enabled: true
```

## Tools

| Tool | Función | Qué devuelve |
|---|---|---|
| `vox_status` / `auris_status` / `stream_status` | modelo residente y estado | `{service, model, state, loaded}` |
| `vox_doctor` / `auris_doctor` / `stream_doctor` | disco, RAM, modelo, salud de misakid | JSON de diagnóstico |
| `vox_models` / `auris_models` / `stream_models` | catálogo e instalación | lista de modelos |
| `vox_speak` | encola TTS | `{job_id}` |
| `auris_transcribe` | transcribe un archivo de audio | `{text, lang}` |
| `vox_jobs` / `auris_jobs` | lista de jobs | lista de jobs |
| `vox_job` / `auris_job` | estado/resultado de un job | un job |
| `vox_load` / `auris_load` / `stream_load` | carga un modelo | estado tras la carga |
| `vox_unload` / `auris_unload` / `stream_unload` | libera el residente | estado tras la descarga |

`--read-only` no registra las tools de escritura.

`streamd` no expone jobs, así que no hay `stream_jobs`: el cliente vería tools que el daemon no
puede cumplir.

### Alcance real por tool

- `*_status`, `*_doctor`, `*_models`: lectura pura del daemon. No escriben nada.
- `*_jobs`, `*_job`: lectura del journal de jobs del daemon. Los jobs no sobreviven un reinicio.
- `*_load`, `*_unload`: cambian el modelo residente del daemon. El daemon decide si la carga es
  posible (modelo instalado, RAM disponible) y devuelve el error honesto si no puede.
- `vox_speak`: encola TTS en `voxd` y devuelve el `job_id`. El WAV lo escribe `voxd` en su
  directorio de salida, no el MCP.
- `auris_transcribe`: **sube el archivo a `aurisd` y devuelve el texto**. El MCP abre el archivo
  del path que le pasan, lo normaliza a WAV PCM 16 kHz mono (WAV entra directo; MP3 y OGG se
  convierten con ffmpeg) y lo manda como multipart. La conversión es temporal y se borra al
  terminar: nunca queda en el volumen de datos.

## Qué ve el MCP del host

En Compose el servicio `mcp` monta dos volúmenes:

| Host | Contenedor | Modo |
|---|---|---|
| `${SONUS_HOME:-${HOME}/Services/sonus}/output` | `/output` | lectura/escritura |
| `${SONUS_MEDIA:-${HOME}/Media}` | `/media` | solo lectura |

`/media` es de solo lectura: el MCP transcribe, no escribe audio de entrada. `/output` existe
para que el MCP pueda leer los WAV que deja `voxd` y devolver la ruta que el host puede abrir.

Los paths que llegan por `auris_transcribe` son **paths del host**. El MCP los traduce a las
rutas montadas antes de abrirlos, con dos variables:

| Variable | Significado |
|---|---|
| `SONUS_MCP_MEDIA_HOST` | raíz del media en el host, por ejemplo `${SONUS_MEDIA}` |
| `SONUS_MCP_OUTPUT_HOST` | raíz del output en el host, por ejemplo `${SONUS_HOME}/output` |
| `SONUS_MCP_MEDIA_MOUNT` | dónde está montado dentro del contenedor (por defecto `/media`) |
| `SONUS_MCP_OUTPUT_MOUNT` | dónde está montado dentro del contenedor (por defecto `/output`) |

Sin esas variables el MCP no traduce nada: sirve para correr en el host, donde la ruta del host
ya es la ruta del proceso.

Lo que el MCP **no** ve del host:

- Solo `/output` y `/media`. Nada más del filesystem del host: no hay `~`, ni `/etc`, ni las
  rutas de otros servicios.
- No ve los procesos del host, ni su red, ni sus variables de entorno.
- No ve `/dev/snd`: el micrófono no está montado. La captura es del CLI en el host
  (`streamctl listen`).

## El MCP es plano de control, no transporte de audio

El MCP manda órdenes y lee estados. **No mueve audio como transporte.** Lo que sí hace:

- sube un archivo a `aurisd` para transcribirlo (ida, una vez, por HTTP multipart);
- devuelve rutas y metadatos de jobs.

Lo que **no** hace:

- streaming de ASR por WebSocket (eso es `streamd` con `streamctl` o el cliente de stream);
- streaming de TTS en vivo (eso es `voxd` con `/v1/speech/stream` y el plugin de Hermes);
- captura de micrófono ni detección de devices;
- `config get|set|reset`: hoy es solo CLI.

El camino del audio en vivo va por el CLI y el plugin: micrófono → `streamctl listen` →
`streamd`; Hermes → plugin `sonus-read` → `/v1/speech/stream`.

## Jobs

`vox_speak` y `auris_transcribe` son operaciones cortas para el agente, pero también existen
`/v1/speech/jobs` y `/v1/transcribe/jobs` en los daemons. El MCP devuelve el `job_id`; el agente
consulta `vox_job` o `auris_job` hasta `done` o `failed`.

Los jobs viven en memoria, con retención de los últimos 50. No sobreviven un reinicio; para trabajo
durable, el job debe persistirse fuera del proceso.

## Tests

El test de protocolo (`cmd/sonus-mcp/main_test.go`) usa transporte in-memory y no toca modelos.

Los tests end-to-end (`cmd/sonus-mcp/live_test.go`) llaman a las tools contra los daemons reales.
Están gateados por variable de entorno: sin ella se saltan con la razón explícita.

```bash
# tools de lectura, contra daemons levantados
SONUS_MCP_LIVE=1 go test ./cmd/sonus-mcp -run 'TestToolsLive$' -v

# transcripción, necesita un modelo Whisper cargado en aurisd
SONUS_MCP_LIVE=1 SONUS_MCP_ASR_MODEL=whisper-small-onnx \
  go test ./cmd/sonus-mcp -run TestToolsLiveASR -v

# síntesis, necesita un modelo Kokoro cargado en voxd
SONUS_MCP_LIVE=1 SONUS_MCP_TTS_MODEL=kokoro-82m-onnx \
  go test ./cmd/sonus-mcp -run TestToolsLiveTTS -v
```

Las URLs de los daemons salen de `SONUS_MCP_AURIS_URL`, `SONUS_MCP_VOX_URL` y
`SONUS_MCP_STREAM_URL`; sin ellas se usan las de loopback por defecto. El fixture de audio sale
de `SONUS_MCP_AUDIO`; por defecto es `testdata/stream-es.wav`.

## Seguridad

- Bind a loopback por defecto.
- Si se expone fuera de loopback, usar Tailscale o token; no publicar `0.0.0.0` sin auth.
- `auris_transcribe` lee un path del host: el proceso MCP debe tener acceso a ese path y el path no
  debe venir de un usuario no confiable.
