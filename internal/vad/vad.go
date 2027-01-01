// Package vad wraps Silero VAD from sherpa-onnx.
package vad

import (
	"fmt"
	"os"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"
)

// windowSize es la ventana que espera el detector de Silero.
const windowSize = 512

// Segment es un tramo de voz con su posición absoluta en el audio de entrada.
type Segment struct {
	// Start es el índice del primer sample del tramo, en samples del audio de entrada.
	Start int64
	// Samples son los samples del tramo.
	Samples []float32
}

type VAD struct {
	v *sherpa.VoiceActivityDetector
}

func Open(model string) (*VAD, error) {
	if _, err := os.Stat(model); err != nil {
		return nil, fmt.Errorf("VAD no encontrado: %s", model)
	}
	cfg := sherpa.VadModelConfig{}
	cfg.SileroVad.Model = model
	cfg.SileroVad.Threshold = 0.5
	cfg.SileroVad.MinSilenceDuration = 0.5
	cfg.SileroVad.MinSpeechDuration = 0.25
	cfg.SileroVad.WindowSize = 512
	cfg.SileroVad.MaxSpeechDuration = 20
	cfg.SampleRate = 16000
	cfg.NumThreads = 1
	cfg.Provider = "cpu"
	v := sherpa.NewVoiceActivityDetector(&cfg, 30)
	if v == nil {
		return nil, fmt.Errorf("no se pudo cargar Silero VAD: %s", model)
	}
	return &VAD{v: v}, nil
}

func (v *VAD) Speech(samples []float32) bool {
	if v == nil || v.v == nil || len(samples) == 0 {
		return false
	}
	v.v.AcceptWaveform(samples)
	return v.v.IsSpeech()
}

// Segments recorta el audio en tramos de voz y devuelve el offset de cada
// tramo dentro del audio recibido. El detector se reinicia antes de cada
// llamada, así que los offsets son absolutos respecto de ese audio.
func (v *VAD) Segments(samples []float32) []Segment {
	if v == nil || v.v == nil || len(samples) == 0 {
		return nil
	}
	v.v.Reset()
	// El detector descarta la ventana final incompleta: se rellena con
	// silencio para que el último tramo no pierda samples del audio real.
	padded := samples
	if rem := len(samples) % windowSize; rem != 0 {
		padded = make([]float32, len(samples)+windowSize-rem)
		copy(padded, samples)
	}
	var out []Segment
	for i := 0; i < len(padded); i += windowSize {
		v.v.AcceptWaveform(padded[i : i+windowSize])
		out = append(out, v.drain()...)
	}
	v.v.Flush()
	out = append(out, v.drain()...)
	return trimSegments(out, len(samples))
}

// trimSegments recorta el relleno de silencio del final de los tramos y
// descarta los que quedaron íntegramente fuera del audio real.
func trimSegments(segs []Segment, limit int) []Segment {
	out := segs[:0]
	for _, s := range segs {
		if int(s.Start) >= limit {
			continue
		}
		if end := int(s.Start) + len(s.Samples); end > limit {
			s.Samples = s.Samples[:limit-int(s.Start)]
		}
		out = append(out, s)
	}
	return out
}

// drain vacía la cola de tramos terminados del detector.
func (v *VAD) drain() []Segment {
	var out []Segment
	for !v.v.IsEmpty() {
		seg := v.v.Front()
		if seg == nil {
			break
		}
		out = append(out, Segment{Start: seg.Start, Samples: seg.Samples})
		v.v.Pop()
	}
	return out
}

func (v *VAD) Close() {
	if v != nil && v.v != nil {
		sherpa.DeleteVoiceActivityDetector(v.v)
		v.v = nil
	}
}
