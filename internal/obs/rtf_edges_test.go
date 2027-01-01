package obs

import (
	"math"
	"testing"
)

// TestRTFRechazaNaN falla cuando una operación con audio NaN entra al
// acumulador: NaN no es menor que cero, así que pasa el filtro y envenena el
// promedio, el mínimo y el máximo de la ruta para siempre.
func TestRTFRechazaNaN(t *testing.T) {
	resetEdge(t)
	RecordRTF("tts", math.NaN(), 1)
	RecordRTF("tts", 4, 2)

	stats, ok := Current().RTF.ByKind["tts"]
	if !ok {
		t.Fatalf("falta el tipo tts: %#v", Current().RTF.ByKind)
	}
	if stats.Count != 1 {
		t.Fatalf("count = %d: la operación con audio NaN no debería contar", stats.Count)
	}
	if math.IsNaN(stats.Mean) {
		t.Fatalf("mean = %v: una operación con NaN envenena el promedio", stats.Mean)
	}
	if stats.Mean != 2 {
		t.Fatalf("mean = %v, se esperaba 2 (la única operación válida)", stats.Mean)
	}
	if math.IsNaN(stats.Min) || math.IsNaN(stats.Max) {
		t.Fatalf("min/max = %v/%v", stats.Min, stats.Max)
	}
}

// TestRTFRechazaInfinito falla cuando una operación con audio infinito entra
// al acumulador: el promedio queda en +Inf para siempre.
func TestRTFRechazaInfinito(t *testing.T) {
	resetEdge(t)
	RecordRTF("tts", math.Inf(1), 1)
	RecordRTF("tts", 4, 2)

	stats, ok := Current().RTF.ByKind["tts"]
	if !ok {
		t.Fatalf("falta el tipo tts: %#v", Current().RTF.ByKind)
	}
	if stats.Count != 1 {
		t.Fatalf("count = %d: la operación con audio infinito no debería contar", stats.Count)
	}
	if math.IsInf(stats.Mean, 1) {
		t.Fatalf("mean = %v: una operación infinita envenena el promedio", stats.Mean)
	}
	if stats.Mean != 2 {
		t.Fatalf("mean = %v, se esperaba 2 (la única operación válida)", stats.Mean)
	}
}

// TestRTFNoExponeTiposSinOperaciones falla cuando una operación descartada
// (audio cero) deja el tipo de operación en el snapshot con count 0.
func TestRTFNoExponeTiposSinOperaciones(t *testing.T) {
	resetEdge(t)
	RecordRTF("tts", 0, 5)

	rep := Current()
	if stats, ok := rep.RTF.ByKind["tts"]; ok {
		t.Fatalf("by_kind expone el tipo tts sin ninguna operación registrada: %#v", stats)
	}
	if rep.RTF.Overall.Count != 0 {
		t.Fatalf("overall.count = %d", rep.RTF.Overall.Count)
	}
}

// TestRTFCeroYNegativoNoSeRegistra cubre los bordes del filtro de RTF: audio
// o procesamiento en cero o negativo no pueden entrar al acumulador.
func TestRTFCeroYNegativoNoSeRegistra(t *testing.T) {
	resetEdge(t)
	RecordRTF("tts", 0, 5)
	RecordRTF("tts", 10, 0)
	RecordRTF("tts", -1, 5)
	RecordRTF("tts", 10, -1)

	rep := Current()
	if rep.RTF.Overall.Count != 0 {
		t.Fatalf("overall.count = %d", rep.RTF.Overall.Count)
	}
	if rep.RTF.Overall.Aggregate != 0 {
		t.Fatalf("overall.aggregate = %v", rep.RTF.Overall.Aggregate)
	}
}

// TestRTFConKindVacioUsaUnknown documenta el normalizador del tipo de
// operación: una cadena vacía se agrupa bajo "unknown".
func TestRTFConKindVacioUsaUnknown(t *testing.T) {
	resetEdge(t)
	RecordRTF("", 4, 2)

	if _, ok := Current().RTF.ByKind["unknown"]; !ok {
		t.Fatalf("by_kind = %#v", Current().RTF.ByKind)
	}
}

// TestAudioSecondsConValoresInvalidos cubre los bordes de la conversión de
// samples a segundos.
func TestAudioSecondsConValoresInvalidos(t *testing.T) {
	cases := []struct {
		samples    int
		sampleRate int
		want       float64
	}{
		{samples: 48000, sampleRate: 24000, want: 2},
		{samples: 0, sampleRate: 24000, want: 0},
		{samples: 100, sampleRate: 0, want: 0},
		{samples: -100, sampleRate: 24000, want: 0},
		{samples: 100, sampleRate: -24000, want: 0},
	}
	for _, c := range cases {
		if got := AudioSeconds(c.samples, c.sampleRate); got != c.want {
			t.Errorf("AudioSeconds(%d, %d) = %v, se esperaba %v", c.samples, c.sampleRate, got, c.want)
		}
	}
}

// TestRTFConAudioNegativoNoSeRegistra documenta que el filtro de RTF cubre
// también el audio negativo.
func TestRTFConAudioNegativoNoSeRegistra(t *testing.T) {
	resetEdge(t)
	RecordRTF("asr", -4, 2)

	if got := Current().RTF.Overall.Count; got != 0 {
		t.Fatalf("overall.count = %d", got)
	}
}
