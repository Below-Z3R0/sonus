package main

import (
	"testing"

	"github.com/Below-Z3R0/sonus/internal/vad"
)

// fakeSegmentSource devuelve los tramos indicados sin depender del modelo.
type fakeSegmentSource struct {
	segs []vad.Segment
}

func (f fakeSegmentSource) Segments(samples []float32) []vad.Segment {
	return f.segs
}

func TestVadSegmenterConvierteLosTramos(t *testing.T) {
	src := fakeSegmentSource{segs: []vad.Segment{
		{Start: 0, Samples: []float32{0.1, 0.2}},
		{Start: 16000, Samples: []float32{0.3}},
	}}
	adapter := vadSegmenter{det: src}

	got := adapter.Segments([]float32{0, 0, 0})
	if len(got) != 2 {
		t.Fatalf("tramos = %d, se esperaban 2", len(got))
	}
	if got[0].Start != 0 || got[1].Start != 16000 {
		t.Fatalf("offsets perdidos: %d y %d", got[0].Start, got[1].Start)
	}
	if len(got[0].Samples) != 2 || len(got[1].Samples) != 1 {
		t.Fatalf("samples perdidos: %d y %d", len(got[0].Samples), len(got[1].Samples))
	}
}

func TestVadSegmenterSinTramosDevuelveVacio(t *testing.T) {
	adapter := vadSegmenter{det: fakeSegmentSource{}}
	if got := adapter.Segments([]float32{0, 0, 0}); len(got) != 0 {
		t.Fatalf("tramos = %d, se esperaban 0", len(got))
	}
}
