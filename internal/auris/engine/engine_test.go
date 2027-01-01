package aurisengine

import (
	"context"
	"strings"
	"testing"

	"github.com/Below-Z3R0/sonus/internal/auris/catalog"
)

// fakeDecoder devuelve un texto fijo por tramo y cuenta las llamadas.
type fakeDecoder struct {
	chunks [][]float32
	text   string
}

func (d *fakeDecoder) Decode(_ int, samples []float32) (string, string) {
	d.chunks = append(d.chunks, samples)
	return d.text, "es"
}

// fakeSegmenter devuelve los segmentos indicados, sin depender del modelo.
type fakeSegmenter struct {
	segments []Segment
}

func (s *fakeSegmenter) Segments(samples []float32) []Segment {
	return s.segments
}

func testEngine(decoder Decoder, segmenter Segmenter) *Engine {
	e := &Engine{decoder: decoder, segmenter: segmenter}
	e.model = catalog.Model{ID: "whisper-turbo-onnx", Profile: catalog.Profile{VADModel: "silero_vad.onnx", ChunkSeconds: 30}}
	return e
}

func TestTranscribeUneSegmentosConEspacio(t *testing.T) {
	samples := make([]float32, 48000)
	decoder := &fakeDecoder{text: "hola"}
	segments := []Segment{
		{Start: 0, Samples: samples[:16000]},
		{Start: 32000, Samples: samples[32000:]},
	}
	e := testEngine(decoder, &fakeSegmenter{segments: segments})

	res, err := e.transcribe(context.Background(), samples, 16000)
	if err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	if res.Text != "hola hola" {
		t.Fatalf("texto = %q, se esperaba %q", res.Text, "hola hola")
	}
	if len(decoder.chunks) != 2 {
		t.Fatalf("tramos decodificados = %d, se esperaban 2", len(decoder.chunks))
	}
	if len(decoder.chunks[0]) != 16000 || len(decoder.chunks[1]) != 16000 {
		t.Fatalf("longitudes de tramo inesperadas: %d y %d", len(decoder.chunks[0]), len(decoder.chunks[1]))
	}
}

func TestTranscribeNoPierdeTextoConSegmentos(t *testing.T) {
	samples := make([]float32, 48000)
	decoder := &fakeDecoder{text: "palabra"}
	segments := []Segment{
		{Start: 0, Samples: samples[:8000]},
		{Start: 16000, Samples: samples[16000:24000]},
		{Start: 40000, Samples: samples[40000:]},
	}
	e := testEngine(decoder, &fakeSegmenter{segments: segments})

	res, err := e.transcribe(context.Background(), samples, 16000)
	if err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	if got := strings.Count(res.Text, "palabra"); got != 3 {
		t.Fatalf("palabras en el texto = %d, se esperaban 3 (%q)", got, res.Text)
	}
}

func TestTranscribeSinVADUsaVentanasFijas(t *testing.T) {
	samples := make([]float32, 16000*70)
	decoder := &fakeDecoder{text: "texto"}
	e := testEngine(decoder, nil)

	res, err := e.transcribe(context.Background(), samples, 16000)
	if err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	if len(decoder.chunks) != 3 {
		t.Fatalf("tramos = %d, se esperaban 3 (30 s + 30 s + 10 s)", len(decoder.chunks))
	}
	if len(decoder.chunks[0]) != 16000*30 {
		t.Fatalf("primer tramo = %d samples, se esperaban %d", len(decoder.chunks[0]), 16000*30)
	}
	if len(decoder.chunks[2]) != 16000*10 {
		t.Fatalf("tercer tramo = %d samples, se esperaban %d", len(decoder.chunks[2]), 16000*10)
	}
	if !strings.Contains(res.Text, "texto") {
		t.Fatalf("texto = %q", res.Text)
	}
}

func TestTranscribeVADOSilenteVuelveAWindows(t *testing.T) {
	samples := make([]float32, 16000*70)
	decoder := &fakeDecoder{text: "texto"}
	e := testEngine(decoder, &fakeSegmenter{})

	if _, err := e.transcribe(context.Background(), samples, 16000); err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	if len(decoder.chunks) != 3 {
		t.Fatalf("tramos = %d, se esperaban 3 sin voz detectada", len(decoder.chunks))
	}
}

func TestTranscribePresetSinVADIgnoraElSegmentador(t *testing.T) {
	samples := make([]float32, 16000*70)
	decoder := &fakeDecoder{text: "texto"}
	e := testEngine(decoder, &fakeSegmenter{segments: []Segment{{Start: 0, Samples: samples[:8000]}}})
	e.model.Profile.VADModel = ""

	if _, err := e.transcribe(context.Background(), samples, 16000); err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	if len(decoder.chunks) != 3 {
		t.Fatalf("tramos = %d, se esperaban 3 con el preset sin VAD", len(decoder.chunks))
	}
}

func TestTranscribeSinModeloDaError(t *testing.T) {
	e := &Engine{}
	if _, err := e.transcribe(context.Background(), make([]float32, 100), 16000); err == nil {
		t.Fatal("se esperaba error sin modelo cargado")
	}
}
