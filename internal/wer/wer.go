// Package wer calcula la tasa de error de palabra entre una referencia y una
// transcripción, con una normalización de texto fija y testeable.
package wer

import (
	"strings"
	"unicode"
)

// Stats son los conteos deedition de una comparación entre dos textos.
type Stats struct {
	Substitutions int `json:"substitutions"`
	Deletions     int `json:"deletions"`
	Insertions    int `json:"insertions"`
	RefWords      int `json:"ref_words"`
	HypWords      int `json:"hyp_words"`
}

// Errors es el total de errores de palabra de la comparación.
func (s Stats) Errors() int { return s.Substitutions + s.Deletions + s.Insertions }

// Rate es el WER: errores sobre palabras de referencia.
func (s Stats) Rate() float64 {
	if s.RefWords == 0 {
		if s.HypWords == 0 {
			return 0
		}
		return 1
	}
	return float64(s.Errors()) / float64(s.RefWords)
}

// Normalize pasa el texto a minúsculas, convierte puntuación y símbolos en
// espacios y colapsa los espacios repetidos.
func Normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	pendingSpace := false
	wrote := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if pendingSpace && wrote {
				b.WriteByte(' ')
			}
			pendingSpace = false
			wrote = true
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		pendingSpace = true
	}
	return b.String()
}

// Words parte el texto normalizado en palabras.
func Words(s string) []string {
	n := Normalize(s)
	if n == "" {
		return nil
	}
	return strings.Fields(n)
}

// Compare alinea las palabras de la referencia y de la transcripción y cuenta
// sustituciones, borrados e inserciones.
func Compare(reference, hypothesis string) Stats {
	ref := Words(reference)
	hyp := Words(hypothesis)
	st := Stats{RefWords: len(ref), HypWords: len(hyp)}

	n, m := len(ref), len(hyp)
	dist := make([][]int, n+1)
	for i := range dist {
		dist[i] = make([]int, m+1)
		dist[i][0] = i
	}
	for j := 0; j <= m; j++ {
		dist[0][j] = j
	}
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			cost := 1
			if ref[i-1] == hyp[j-1] {
				cost = 0
			}
			best := dist[i-1][j-1] + cost
			if v := dist[i-1][j] + 1; v < best {
				best = v
			}
			if v := dist[i][j-1] + 1; v < best {
				best = v
			}
			dist[i][j] = best
		}
	}

	i, j := n, m
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && ref[i-1] == hyp[j-1] && dist[i][j] == dist[i-1][j-1]:
			i--
			j--
		case i > 0 && j > 0 && dist[i][j] == dist[i-1][j-1]+1:
			st.Substitutions++
			i--
			j--
		case i > 0 && dist[i][j] == dist[i-1][j]+1:
			st.Deletions++
			i--
		default:
			st.Insertions++
			j--
		}
	}
	return st
}

// Total suma los conteos de una tanda de comparaciones.
func Total(all []Stats) Stats {
	var t Stats
	for _, s := range all {
		t.Substitutions += s.Substitutions
		t.Deletions += s.Deletions
		t.Insertions += s.Insertions
		t.RefWords += s.RefWords
		t.HypWords += s.HypWords
	}
	return t
}
