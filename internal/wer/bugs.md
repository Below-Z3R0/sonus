# Bugs y refactors — wer

## BAJO — El `id` de FLEURS no es único y el corpus quedó mal armado

**Dónde:** `scripts/fetch-wer-corpus.sh` (extracción) y `cmd/werbench/main.go` (carga del corpus)

**Qué se rompe:** el corpus descargado tenía 408 líneas de manifiesto sobre solo 150 archivos de
audio: 258 de los 408 pares apuntaban al audio de otro par. El WER medido sobre ese corpus no era
el WER del par.

**Cómo se reproduce:** la columna `id` de FLEURS identifica la frase leída, no el audio: varios
hablantes leen la misma frase y repiten el `id`. Con el script anterior, cada fila repetida
sobrescribía el WAV anterior con el mismo nombre y el manifiesto acumulaba líneas duplicadas.

```bash
./scripts/fetch-wer-corpus.sh --split validation --force
ls "$DEST/audio" | wc -l   # 150 antes del fix, 408 después
```

**Impacto:** el número reportado no correspondía al audio evaluado. Un WER medido así es
inexplicado: ni bueno ni malo, sólo falso.

**Fix propuesto:** aplicado. El id del par es `id-<nombre del archivo de audio>` (el nombre del WAV
de FLEURS es único por par) y la extracción borra los WAV viejos antes de reescribir el manifiesto.

---

## BAJO — Los flags después del directorio no se parseaban

**Dónde:** `cmd/werbench/main.go`

**Qué se rompe:** `werbench run <dir> --backend both` ignoraba todos los flags y medias siempre
contra `streamd`, en silencio.

**Cómo se reproduce:** el paquete `flag` de Go corta el parseo en el primer argumento posicional.
El directorio del corpus va antes que los flags en el uso documentado, así que `--backend auris`,
`--limit` y `--json` nunca llegaban al parser.

**Impacto:** el comando reportaba un WER, pero del backend equivocado, sin avisar. Era el modo
usado para comparar los dos caminos de ASR.

**Fix propuesto:** aplicado. El parseo se separa con `cliutil.SplitFlags` (que ya existía en
`internal/cliutil` para `aurisctl` y `voxctl`) y quedó en `parseRunArgs`, una función testeable.

---

## MEDIO — El WER agregado y el macro-WER no coinciden, y solo se citaba uno

**Dónde:** `cmd/werbench/main.go` (salida de `printReport`)

**Qué se rompe:** la salida reporta dos números distintos (`wer=` micro y `macro=`) sin explicar
cuál es cuál. Citar el que sale primero creaba la impresión de que eran equivalentes.

**Cómo se reproduce:** el micro-WER pondera por palabras de referencia; el macro-WER promedia las
tasas por par. Con frases de distinta longitud los dos difieren.

**Impacto:** dos corridas parecidas pueden "dar" números distintos según cuál se cite, y comparar
contra un número publicado de FLEURS con el equivocado no sirve.

**Fix propuesto:** no corregido, documentado. `docs/AUDIT.md` dice cuál se cita y por qué. La
salida nombra los dos (`wer=` y `macro=`). Endurecer el CLI para que solo exponga uno es una decisión
de producto, no de este módulo.

---

## Resueltos

### El manifiesto del corpus no coincidía con los archivos de audio

- **Causa:** la columna `id` de FLEURS se repite entre hablantes de la misma frase.
- **Comportamiento anterior:** 408 líneas de manifiesto sobre 150 WAV; los pares duplicados
  apuntaban al último audio escrito con ese id.
- **Comportamiento nuevo:** 408 pares, cada id único (`id-<archivo>`), con un WAV por línea del
  manifiesto.
- **Fix:** `scripts/fetch-wer-corpus.sh` usa el nombre del WAV de FLEURS como parte del id y limpia
  los audios viejos antes de reextraer.
- **Test que lo cubre:** no hay test unitario: es un script con estado externo. La verificación es
  `ls "$DEST/audio" | wc -l` igual al número de líneas del manifiesto.
