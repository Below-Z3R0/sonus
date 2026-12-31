package vad

import (
	"os"
	"path/filepath"
	"testing"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"
)

// modelPath devuelve el modelo Silero instalado o la ruta esperada.
func modelPath() string {
	if p := os.Getenv("SONUS_VAD_MODEL"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Services", "sonus", "models", "vad", "silero_vad.onnx")
}

// speechFixture devuelve voz real del fixture del repo.
func speechFixture(t *testing.T) []float32 {
	t.Helper()
	wave := sherpa.ReadWave(filepath.Join("..", "..", "testdata", "stream-es.wav"))
	if wave == nil {
		t.Fatal("no se pudo leer testdata/stream-es.wav")
	}
	if len(wave.Samples) < 32000 {
		t.Fatalf("fixture muy corto: %d samples", len(wave.Samples))
	}
	return wave.Samples
}

func TestOpenFallaSinModelo(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "no-existe.onnx")); err == nil {
		t.Fatal("se esperaba error con un modelo inexistente")
	}
}

func TestSegmentsSeparaVozSilencioVoz(t *testing.T) {
	path := modelPath()
	if path == "" {
		t.Skip("no se pudo resolver la ruta del modelo VAD")
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("modelo VAD no instalado en %s: se omite el test de segmentación", path)
	}
	v, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer v.Close()

	speech := speechFixture(t)
	audio := make([]float32, 0, 3*16000)
	audio = append(audio, speech[:16000]...)
	audio = append(audio, make([]float32, 16000)...)
	audio = append(audio, speech[:16000]...)

	segments := v.Segments(audio)
	if len(segments) != 2 {
		t.Fatalf("segmentos = %d, se esperaban 2", len(segments))
	}
	if segments[0].Start <= 0 || segments[0].Start >= int64(len(audio)) {
		t.Fatalf("start del primer segmento fuera de rango: %d", segments[0].Start)
	}
	if segments[1].Start <= segments[0].Start {
		t.Fatalf("los segmentos no avanzan: %d <= %d", segments[1].Start, segments[0].Start)
	}
	if segments[1].Start <= 16000 {
		t.Fatalf("el segundo segmento arranca antes del final del silencio: %d", segments[1].Start)
	}
	for i, s := range segments {
		if len(s.Samples) == 0 {
			t.Fatalf("segmento %d sin samples", i)
		}
	}
}

func TestSegmentsEsDeterminista(t *testing.T) {
	path := modelPath()
	if path == "" {
		t.Skip("no se pudo resolver la ruta del modelo VAD")
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("modelo VAD no instalado en %s: se omite el test de segmentación", path)
	}
	v, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer v.Close()

	speech := speechFixture(t)
	audio := make([]float32, 0, 48000)
	audio = append(audio, speech[:16000]...)
	audio = append(audio, make([]float32, 16000)...)
	audio = append(audio, speech[:16000]...)

	first := v.Segments(audio)
	second := v.Segments(audio)
	if len(first) != len(second) {
		t.Fatalf("segmentos=%d y %d entre llamadas", len(first), len(second))
	}
	for i := range first {
		if first[i].Start != second[i].Start {
			t.Fatalf("start %d difiere entre llamadas: %d vs %d", i, first[i].Start, second[i].Start)
		}
	}
}

func TestSegmentsNoPierdeLaCola(t *testing.T) {
	path := modelPath()
	if path == "" {
		t.Skip("no se pudo resolver la ruta del modelo VAD")
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("modelo VAD no instalado en %s: se omite el test de segmentación", path)
	}
	v, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer v.Close()

	speech := speechFixture(t)
	audio := make([]float32, 0, 3*16000)
	audio = append(audio, speech[:16000]...)
	audio = append(audio, make([]float32, 16000)...)
	audio = append(audio, speech[:16000]...)

	segments := v.Segments(audio)
	if len(segments) == 0 {
		t.Fatal("no se detectaron tramos")
	}
	last := segments[len(segments)-1]
	end := int(last.Start) + len(last.Samples)
	// El fixture termina en voz: el último tramo tiene que llegar al final.
	if end < len(audio)-64 {
		t.Fatalf("el último tramo termina en %d y el audio en %d: se perdió la cola", end, len(audio))
	}
	for i, s := range segments {
		if int(s.Start) >= len(audio) {
			t.Fatalf("tramo %d empieza fuera del audio: %d", i, s.Start)
		}
		if int(s.Start)+len(s.Samples) > len(audio) {
			t.Fatalf("tramo %d termina fuera del audio: %d", i, int(s.Start)+len(s.Samples))
		}
		for j, sample := range s.Samples {
			if sample != audio[int(s.Start)+j] {
				t.Fatalf("tramo %d difiere del audio en la muestra %d", i, j)
			}
		}
	}
}

func TestSpeechNoCambio(t *testing.T) {
	path := modelPath()
	if path == "" {
		t.Skip("no se pudo resolver la ruta del modelo VAD")
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("modelo VAD no instalado en %s: se omite el test de Speech", path)
	}
	v, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer v.Close()

	speech := speechFixture(t)
	if !v.Speech(speech[:16000]) {
		t.Fatal("Speech devolvió false con voz real")
	}
}
