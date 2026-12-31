# Tests — wer

## Cómo correrlos

```bash
go test ./internal/wer/ -v
```

## Casos

| Test | Qué prueba | Entrada | Salida esperada |
|---|---|---|---|
| `TestNormalize` | La normalización: minúsculas, puntuación a espacio, espacios colapsados, acentos y dígitos conservados | 8 casos: `"HOLA esto"`, `"Hola, esto es una prueba."`, `"  hola   esto  "`, `"¿Qué tal, señor?"`, `"ÁÉÍÓÚ Ñandú"`, `"Tengo 3 gatos!"`, `""`, `"!!! ..."` | `"hola esto"`, `"hola esto es una prueba"`, `"hola esto"`, `"qué tal señor"`, `"áéíóú ñandú"`, `"tengo 3 gatos"`, `""`, `""` |
| `TestComparePerfect` | Una transcripción idéntica a la referencia da 0 errores | `"Hola, esto es una prueba."` vs `"hola esto es una prueba"` | 0 errores, tasa 0, 5 palabras de cada lado |
| `TestCompareExtraWord` | Una palabra de más cuenta como inserción | `"hola esto es una"` vs `"hola esto es una prueba"` | 1 inserción, 0 borrados, 0 sustituciones, tasa 0.25 |
| `TestCompareMissingWord` | Una palabra de menos cuenta como borrado | `"hola esto es una"` vs `"hola es una"` | 1 borrado, 0 inserciones, 0 sustituciones, tasa 0.25 |
| `TestCompareSubstitution` | Una palabra distinta cuenta como sustitución | `"hola esto es una"` vs `"hola eso es una"` | 1 sustitución, 0 borrados, 0 inserciones, tasa 0.25 |
| `TestCompareMixed` | El alineamiento reparte bien sustituciones y borrados en un caso mixto | `"el perro grande ladra fuerte"` vs `"el gato pequeño ladra"` | 5 palabras de referencia, 3 errores (2 sustituciones, 1 borrado) |
| `TestCompareEmptyReference` | El caso degenerado: referencia vacía | `""` vs `""`, y `""` vs `"hola"` | tasa 0 y tasa 1 |
| `TestTotal` | El agregado suma conteos, no promedia tasas | 2 comparaciones, una perfecta y una con un borrado | 8 palabras de referencia, 1 error, tasa 0.125 |

## Qué NO está cubierto

- La normalización con alfabetos no latinos (cirílico, CJK, devanagari): `Normalize` conserva lo que
  `unicode.IsLetter` acepta, pero no hay test que lo fije. El corpus medido es español.
- El comportamiento con texto muy largo: la matriz de Levenshtein es O(palabras de referencia ×
  palabras de hipótesis) en memoria, y no hay test que mida ese costo.
- La comparación de textos con acentos distintos ("perro" vs "perró"): `Normalize` no hace
  equivalencias fonéticas, así que cuentan como sustitución. Es el comportamiento correcto para WER,
  pero no está fijado por un test.
- El tie-break del alineamiento cuando hay varias alineaciones con el mismo número de errores: el
  DP elige una, y la distribución de sustituciones contra inserciones puede variar. No hay test que
  fije esa elección.
