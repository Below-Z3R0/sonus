#!/usr/bin/env bash
# Baja el corpus español de FLEURS y lo deja listo para werbench.
#
# El corpus vive en el volumen de modelos (no en el repo): pesa y tiene su
# propia licencia (CC BY 4.0). Al repo solo llega este script.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
LANG_ID="es_419"
SPLIT="validation"
LIMIT=0
FORCE=0
KEEP_PARQUET=1
PYTHON_BIN="${WER_PYTHON:-python3}"

usage() {
  cat <<'EOF'
uso: fetch-wer-corpus.sh [flags]

  --split NAME     split de FLEURS: validation|test|train (default: validation)
  --limit N        cantidad máxima de pares a extraer (0 = todos)
  --dest DIR       directorio del corpus (default: <models>/wer/fleurs-es_419)
  --keep-parquet   conserva el parquet descargado (default: sí)
  --no-parquet     borra el parquet después de extraer
  --force          reextrae aunque el corpus ya exista
  -h, --help       esta ayuda

El corpus queda en <dir>/audio/<id>.wav (PCM16 mono 16 kHz) y
<dir>/transcripts.tsv (id<TAB>referencia). La licencia y la cita quedan en
<dir>/LICENSE.md.
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --split) SPLIT="${2:?falta el valor de --split}"; shift 2 ;;
    --limit) LIMIT="${2:?falta el valor de --limit}"; shift 2 ;;
    --dest) DEST="${2:?falta el valor de --dest}"; shift 2 ;;
    --no-parquet) KEEP_PARQUET=0; shift ;;
    --keep-parquet) KEEP_PARQUET=1; shift ;;
    --force) FORCE=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "flag desconocido: $1" >&2; usage >&2; exit 2 ;;
  esac
done

models_dir() {
  if [ -n "${SONUS_MODELS_DIR:-}" ]; then
    printf '%s' "$SONUS_MODELS_DIR"
    return
  fi
  local root="${SONUS_HOME:-$HOME/Services/sonus}"
  printf '%s/models' "$root"
}

MODELS_DIR="$(models_dir)"
if [ -z "${DEST:-}" ]; then
  DEST="$MODELS_DIR/wer/fleurs-$LANG_ID"
fi

PARQUET_API="https://huggingface.co/api/datasets/google/fleurs/parquet"
PARQUET_BASE="https://huggingface.co/api/datasets/google/fleurs/parquet/$LANG_ID/$SPLIT/0.parquet"
LICENSE_FILE="LICENSE.md"

if [ "$FORCE" -eq 0 ] && [ -f "$DEST/transcripts.tsv" ] && [ -d "$DEST/audio" ]; then
  echo "corpus ya existe en $DEST (usá --force para reextraer)"
  exit 0
fi

command -v curl >/dev/null || { echo "falta curl" >&2; exit 1; }
command -v "$PYTHON_BIN" >/dev/null || { echo "falta $PYTHON_BIN" >&2; exit 1; }
if ! "$PYTHON_BIN" -c "import pyarrow" >/dev/null 2>&1; then
  cat >&2 <<EOF
falta pyarrow en $PYTHON_BIN. Se lee el parquet con pyarrow, no con la CLI.
Instalalo en un entorno propio (no en el sistema):

  $PYTHON_BIN -m pip install --target ~/.cache/sonus/pyarrow pyarrow
  PYTHONPATH=~/.cache/sonus/pyarrow $0 "\$@"

O usá otro intérprete con WER_PYTHON=/ruta/a/python3.
EOF
  exit 1
fi

mkdir -p "$DEST"
PARQUET_FILE="$DEST/$LANG_ID-$SPLIT.parquet"

echo "== URLs del parquet =="
if ! timeout 120 curl -sS --fail "$PARQUET_API" -o "$DEST/.parquet-index.json"; then
  echo "no se pudo consultar $PARQUET_API" >&2
  exit 1
fi
"$PYTHON_BIN" - "$DEST/.parquet-index.json" "$LANG_ID" "$SPLIT" <<'PY'
import json, sys
index, lang_id, split = sys.argv[1], sys.argv[2], sys.argv[3]
with open(index, encoding="utf-8") as fh:
    data = json.load(fh)
if lang_id not in data:
    raise SystemExit(f"el dataset no tiene el idioma {lang_id}")
if split not in data[lang_id]:
    raise SystemExit(f"el idioma {lang_id} no tiene el split {split}")
print(f"{lang_id}/{split}: {len(data[lang_id][split])} parquet")
for url in data[lang_id][split]:
    print(url)
PY
rm -f "$DEST/.parquet-index.json"

echo "== Descarga del parquet =="
if [ ! -s "$PARQUET_FILE" ]; then
  timeout 1800 curl -sS --fail -L --retry 3 --retry-delay 5 \
    -o "$PARQUET_FILE.part" "$PARQUET_BASE"
  mv "$PARQUET_FILE.part" "$PARQUET_FILE"
fi
ls -lh "$PARQUET_FILE"

echo "== Extracción =="
WER_LANG_ID="$LANG_ID" WER_SPLIT="$SPLIT" WER_LIMIT="$LIMIT" \
WER_DEST="$DEST" WER_PARQUET="$PARQUET_FILE" timeout 1800 "$PYTHON_BIN" - <<'PY'
import os, struct, sys, wave

import pyarrow.parquet as pq

dest = os.environ["WER_DEST"]
lang_id = os.environ["WER_LANG_ID"]
split = os.environ["WER_SPLIT"]
limit = int(os.environ["WER_LIMIT"])
parquet = os.environ["WER_PARQUET"]

audio_dir = os.path.join(dest, "audio")
os.makedirs(audio_dir, exist_ok=True)
# El manifiesto se reescribe entero: los audios viejos sobrantes se van.
for stale in os.listdir(audio_dir):
    if stale.endswith(".wav"):
        os.remove(os.path.join(audio_dir, stale))


def wav_samples(raw):
    """Devuelve (samples_float, rate, channels) de un WAV RIFF."""
    if raw[:4] != b"RIFF" or raw[8:12] != b"WAVE":
        raise ValueError("no es un WAV RIFF")
    fmt_tag = channels = rate = bits = None
    data = b""
    pos = 12
    while pos + 8 <= len(raw):
        cid = raw[pos : pos + 4]
        size = struct.unpack("<I", raw[pos + 4 : pos + 8])[0]
        body = raw[pos + 8 : pos + 8 + size]
        if cid == b"fmt ":
            fmt_tag, channels, rate, _, _, bits = struct.unpack("<HHIIHH", body[:16])
        elif cid == b"data":
            data = body
        pos += 8 + size + (size % 2)
    if fmt_tag == 1 and bits == 16:
        count = len(data) // 2
        samples = [v / 32768.0 for v in struct.unpack("<%dh" % count, data[: count * 2])]
    elif fmt_tag == 3 and bits == 32:
        count = len(data) // 4
        samples = list(struct.unpack("<%df" % count, data[: count * 4]))
    else:
        raise ValueError(f"WAV con formato no soportado: tag={fmt_tag} bits={bits}")
    return samples, rate, channels


def write_wav(path, samples, rate):
    with wave.open(path, "wb") as out:
        out.setnchannels(1)
        out.setsampwidth(2)
        out.setframerate(rate)
        pcm = bytearray()
        for value in samples:
            if value > 1.0:
                value = 1.0
            elif value < -1.0:
                value = -1.0
            pcm += struct.pack("<h", int(round(value * 32767.0)))
        out.writeframes(bytes(pcm))


table = pq.read_table(parquet, columns=["id", "audio", "raw_transcription", "transcription", "language"])
rows = table.to_pylist()
print(f"parquet: {len(rows)} filas (lang_id={lang_id}, split={split})")

manifest = os.path.join(dest, "transcripts.tsv")
written = 0
skipped = 0
seen = set()
with open(manifest, "w", encoding="utf-8") as out:
    out.write(f"# FLEURS {lang_id}/{split}: id<TAB>raw_transcription\n")
    for row in rows:
        if limit and written >= limit:
            break
        reference = (row.get("raw_transcription") or "").replace("\t", " ").replace("\n", " ").strip()
        if not reference:
            skipped += 1
            continue
        audio = row["audio"]
        raw = audio["bytes"]
        if not raw:
            skipped += 1
            continue
        # La columna id de FLEURS se repite: varios hablantes leen la misma frase.
        # El nombre del archivo de audio es lo unico unico de cada par.
        stem = os.path.splitext(os.path.basename(audio["path"]))[0]
        pair_id = f"{row['id']}-{stem}"
        if pair_id in seen:
            skipped += 1
            continue
        seen.add(pair_id)
        samples, rate, channels = wav_samples(raw)
        if channels != 1 or rate != 16000:
            skipped += 1
            continue
        write_wav(os.path.join(audio_dir, pair_id + ".wav"), samples, rate)
        out.write(f"{pair_id}\t{reference}\n")
        written += 1
print(f"escritos: {written} pares, salteados: {skipped}")
if written == 0:
    raise SystemExit("no se extrajo ningún par")
PY

if [ "$KEEP_PARQUET" -eq 0 ]; then
  rm -f "$PARQUET_FILE"
fi

cat > "$DEST/$LICENSE_FILE" <<'EOF'
# Corpus FLEURS (español)

## Fuente

- Dataset: `google/fleurs` en Hugging Face.
- Config: `es_419` (español de España). Split: el que se descargó con el script.
- Parquet: `https://huggingface.co/api/datasets/google/fleurs/parquet/es_419/<split>/0.parquet`
- Proyecto: https://github.com/google-research/fleurs

## Licencia

El dataset FLEURS se distribuye bajo **CC BY 4.0** (Creative Commons Attribution 4.0
International). https://creativecommons.org/licenses/by/4.0/

El audio es de hablantes de la variedad `es_419` y fue recolectado por Google para
evaluación de representaciones de voz multilingüe.

## Cita

```
@article{fleurs2022arxiv,
  title = {FLEURS: Few-shot Learning Evaluation of Universal Representations of Speech},
  author = {Conneau, Alexis and Ma, Min and Khanuja, Simran and Zhang, Yu and Axelrod, Vera and Dalmia, Siddharth and Riesa, Jason and Rivera, Clara and Bapna, Ankur},
  journal = {arXiv preprint arXiv:2205.12446},
  url = {https://arxiv.org/abs/2205.12446},
  year = {2022},
}
```

## Qué hay en este directorio

- `audio/<id>.wav`: audio PCM16 mono 16 kHz, extraído del parquet.
- `transcripts.tsv`: `id<TAB>raw_transcription` (referencia con mayúsculas y puntuación).
- `LICENSE.md`: este archivo.

El WER de `werbench` normaliza mayúsculas y quita puntuación antes de comparar,
por eso `raw_transcription` y `transcription` dan el mismo WER.

Este corpus no se commitea al repo: vive en el volumen de modelos de Sonus.
EOF

echo "== Listo =="
echo "corpus:  $DEST"
echo "pares:   $(($(wc -l < "$DEST/transcripts.tsv") - 1))"
echo "licencia: $DEST/$LICENSE_FILE"
