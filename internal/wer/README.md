# wer

## Qué es y por qué existe

Calcula la tasa de error de palabra (WER) entre una transcripción y su referencia. Existía un hueco
concreto: la decisión de promover `kroko-es-128L` se apoyaba en una prueba manual con un fixture
corto, sin número. Sin una métrica comparable, "es mejor" es una intuición.

El cálculo vive separado de la red y de los daemons: es una función pura sobre texto, con su propia
normalización, para que el mismo número sea reproducible contra `streamd` (streaming) y contra
`aurisd` (offline).

## Qué NO hace

- No transcribe: recibe el texto ya transcrito y lo compara con la referencia.
- No baja el corpus: eso vive en `scripts/fetch-wer-corpus.sh`, en el volumen de modelos.
- No define qué es "correcto" más allá del WER: no calculaCER, WER ponderado por hablante ni
  significancia estadística.

## Features

### Normalización del texto

- **Entrada:** una cadena de texto en cualquier idioma.
- **Salida:** la cadena en minúsculas, sin puntuación ni símbolos, con los espacios colapsados.
- **Errores:** ninguno. Un texto vacío o solo puntuación devuelve la cadena vacía.

### Comparación de dos textos

- **Entrada:** la referencia y la hipótesis, en texto libre.
- **Salida:** `Stats` con sustituciones, borrados, inserciones y palabras de cada lado; `Rate()` es
  el WER (errores sobre palabras de referencia).
- **Errores:** ninguno. Si la referencia está vacía y la hipótesis no, el WER es 1.

### Agregado de una tanda

- **Entrada:** un slice de `Stats`.
- **Salida:** un `Stats` con los conteos sumados; el WER agregado sale de `Rate()`.
- **Errores:** ninguno.

## Cómo lo consume otro módulo

```go
func Compare(reference, hypothesis string) Stats
func Total(all []Stats) Stats
func Normalize(s string) string
func Words(s string) []string
```

- `Compare` alinea con distancia de Levenshtein sobre palabras: cuenta la sustitución, el borrado y
  la inserción óptimos.
- `Stats.Rate()` divide por las palabras de referencia; con referencia vacía y hipótesis no vacía
  devuelve 1.
- No tiene estado propio: todo es función pura sobre sus argumentos.

El comando `cmd/werbench` es el consumidor en el repo: orquesta la transcripción y usa este paquete
para el cálculo.

## Archivos

| Archivo | Líneas | Qué hace | Expone | Depende de |
|---|---|---|---|---|
| `wer.go` | 129 | Normaliza texto y calcula el WER por alineación de Levenshtein | `Stats`, `Normalize`, `Words`, `Compare`, `Total` | — |
| `wer_test.go` | 114 | Casos conocidos a mano de normalización y conteo de errores | — | — |

## Decisiones

### Normalizar antes de comparar, y en una función aparte

- **Por qué:** la referencia de FLEURS trae mayúsculas y puntuación; el reconocedor devuelve texto
  plano. Sin normalizar, el WER mide el formato y no la transcripción.
- **Alternativa descartada:** comparar token a token con el texto crudo, "ajustando" a mano. No es
  reproducible.
- **Costo:** el WER no distingue mayúsculas ni puntuación; dos transcripciones que solo difieren en
  eso dan 0.

### Levenshtein sobre palabras, no sobre caracteres

- **Por qué:** el WER es una métrica de palabra. El alineamiento por caracteres mide distancia
  fonética, que es otra pregunta.
- **Alternativa descartada:** WER porCharacter con el mismoDP: mezcla dos métricas y no permite
  comparar con los números publicados de FLEURS.
- **Costo:** memoria O(n×m) en el número de palabras; irrelevante para las frases del corpus.

### La referencia vacía con hipótesis no vacía da WER 1

- **Por qué:** es el caso degenerado que un corpus mal armado produce; un WER de 0 ahí escondería
  un audio que el reconocedor no devolvió.
- **Alternativa descartada:** devolver 0 y contar la fila como fallo en el comando.
- **Costo:** el llamador tiene que decidir si eso es un error del corpus o del reconocedor.

### `Total` suma conteos, no promedios de tasas

- **Por qué:** el WER agregado tiene que ponderar por palabras de referencia; el promedio de tasas
  por par le da el mismo peso a "hola" que a una frase de 40 palabras.
- **Alternativa descartada:** macro-WER (promedio de tasas). Se reporta aparte como `macro_wer` en la
  salida del comando, porque es útil para ver la dispersión, pero no es el número de referencia.
- **Costo:** dos números en la salida; el micro-WER y el macro-WER no coinciden y hay que saber
  cuál se cita.
