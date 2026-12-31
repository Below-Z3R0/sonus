package wer

import "testing"

func TestNormalize(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"minusculas", "HOLA esto", "hola esto"},
		{"puntuacion", "Hola, esto es una prueba.", "hola esto es una prueba"},
		{"espacios", "  hola   esto  ", "hola esto"},
		{"signos de apertura", "¿Qué tal, señor?", "qué tal señor"},
		{"acentos", "ÁÉÍÓÚ Ñandú", "áéíóú ñandú"},
		{"numeros", "Tengo 3 gatos!", "tengo 3 gatos"},
		{"vacio", "", ""},
		{"solo puntuacion", "!!! ...", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Normalize(c.in); got != c.want {
				t.Fatalf("Normalize(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestComparePerfect(t *testing.T) {
	st := Compare("Hola, esto es una prueba.", "hola esto es una prueba")
	if st.Errors() != 0 {
		t.Fatalf("errors = %d, want 0 (%+v)", st.Errors(), st)
	}
	if st.Rate() != 0 {
		t.Fatalf("rate = %v, want 0", st.Rate())
	}
	if st.RefWords != 5 || st.HypWords != 5 {
		t.Fatalf("words = %d/%d, want 5/5", st.RefWords, st.HypWords)
	}
}

func TestCompareExtraWord(t *testing.T) {
	st := Compare("hola esto es una", "hola esto es una prueba")
	if st.Insertions != 1 || st.Deletions != 0 || st.Substitutions != 0 {
		t.Fatalf("expected 1 insertion, got %+v", st)
	}
	if st.Errors() != 1 {
		t.Fatalf("errors = %d, want 1", st.Errors())
	}
	if st.Rate() != 0.25 {
		t.Fatalf("rate = %v, want 0.25", st.Rate())
	}
}

func TestCompareMissingWord(t *testing.T) {
	st := Compare("hola esto es una", "hola es una")
	if st.Deletions != 1 || st.Insertions != 0 || st.Substitutions != 0 {
		t.Fatalf("expected 1 deletion, got %+v", st)
	}
	if st.Rate() != 0.25 {
		t.Fatalf("rate = %v, want 0.25", st.Rate())
	}
}

func TestCompareSubstitution(t *testing.T) {
	st := Compare("hola esto es una", "hola eso es una")
	if st.Substitutions != 1 || st.Deletions != 0 || st.Insertions != 0 {
		t.Fatalf("expected 1 substitution, got %+v", st)
	}
	if st.Rate() != 0.25 {
		t.Fatalf("rate = %v, want 0.25", st.Rate())
	}
}

func TestCompareMixed(t *testing.T) {
	st := Compare("el perro grande ladra fuerte", "el gato pequeño ladra")
	if st.RefWords != 5 {
		t.Fatalf("ref words = %d, want 5", st.RefWords)
	}
	if st.Errors() != 3 {
		t.Fatalf("errors = %d, want 3 (%+v)", st.Errors(), st)
	}
	if st.Substitutions != 2 || st.Deletions != 1 {
		t.Fatalf("expected 2 substitutions and 1 deletion, got %+v", st)
	}
}

func TestCompareEmptyReference(t *testing.T) {
	st := Compare("", "")
	if st.Rate() != 0 {
		t.Fatalf("rate = %v, want 0", st.Rate())
	}
	st = Compare("", "hola")
	if st.Rate() != 1 {
		t.Fatalf("rate = %v, want 1", st.Rate())
	}
}

func TestTotal(t *testing.T) {
	all := []Stats{
		Compare("hola esto es una", "hola esto es una"),
		Compare("hola esto es una", "hola es una"),
	}
	tot := Total(all)
	if tot.RefWords != 8 {
		t.Fatalf("ref words = %d, want 8", tot.RefWords)
	}
	if tot.Errors() != 1 {
		t.Fatalf("errors = %d, want 1", tot.Errors())
	}
	if tot.Rate() != 0.125 {
		t.Fatalf("rate = %v, want 0.125", tot.Rate())
	}
}
