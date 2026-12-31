// Package aurisengine wires Whisper ONNX to the Auris lifecycle.
package aurisengine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"

	"github.com/Below-Z3R0/sonus/internal/auris/catalog"
	"github.com/Below-Z3R0/sonus/internal/obs"
)

// vadSampleRate es la frecuencia a la que trabaja el detector de voz.
const vadSampleRate = 16000

// Segment es un tramo de voz con su posición absoluta en el audio de entrada.
type Segment struct {
	// Start es el índice del primer sample del tramo, en samples del audio.
	Start int64
	// Samples son los samples del tramo.
	Samples []float32
}

// Segmenter separa el audio en tramos de voz. Es el puerto del motor: la
// implementación con el detector real la inyecta la composición.
// Segment es un tipo del motor, no del adapter internal/vad: el motor no
// depende del detector concreto.
type Segmenter interface {
	Segments(samples []float32) []Segment
}

// Decoder decodifica un tramo de audio y devuelve texto e idioma.
type Decoder interface {
	Decode(sampleRate int, samples []float32) (text string, lang string)
}

type Engine struct {
	root      string
	mu        sync.Mutex
	rec       *sherpa.OfflineRecognizer
	decoder   Decoder
	segmenter Segmenter
	model     catalog.Model
}

func New(modelsRoot string) *Engine {
	return &Engine{root: modelsRoot}
}

type Result struct {
	Text string `json:"text"`
	Lang string `json:"lang"`
}

// SetSegmenter inyecta el detector de voz. Sin segmenter el motor corta en
// ventanas fijas de 30 s.
func (e *Engine) SetSegmenter(s Segmenter) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.segmenter = s
}

func (e *Engine) Load(id string) error {
	m, ok := catalog.Get(id)
	if !ok {
		return fmt.Errorf("modelo desconocido: %s", id)
	}
	dir, err := findModelDir(e.root, id)
	if err != nil {
		return err
	}
	cfg := sherpa.OfflineRecognizerConfig{}
	cfg.FeatConfig.SampleRate = 16000
	cfg.FeatConfig.FeatureDim = 80
	cfg.ModelConfig.Whisper.Encoder = firstFile(dir, "*encoder*.onnx")
	cfg.ModelConfig.Whisper.Decoder = firstFile(dir, "*decoder*.onnx")
	cfg.ModelConfig.Whisper.Task = "transcribe"
	cfg.ModelConfig.Whisper.EnableTokenTimestamps = 1
	cfg.ModelConfig.Tokens = firstFile(dir, "*tokens.txt")
	if cfg.ModelConfig.Whisper.Encoder == "" || cfg.ModelConfig.Whisper.Decoder == "" || cfg.ModelConfig.Tokens == "" {
		return fmt.Errorf("faltan encoder/decoder/tokens en %s", dir)
	}
	cfg.ModelConfig.NumThreads = 4
	cfg.ModelConfig.Provider = "cpu"
	cfg.DecodingMethod = "greedy_search"

	rec := sherpa.NewOfflineRecognizer(&cfg)
	if rec == nil {
		return fmt.Errorf("Whisper no pudo abrir %s", dir)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec != nil {
		sherpa.DeleteOfflineRecognizer(e.rec)
	}
	e.rec = rec
	e.decoder = &sherpaDecoder{rec: rec}
	e.model = m
	return nil
}

func (e *Engine) Unload() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec != nil {
		sherpa.DeleteOfflineRecognizer(e.rec)
		e.rec = nil
	}
	e.decoder = nil
}

// Transcribe reads a WAV file and returns Whisper's text. The audio is cut by
// voice when a VAD model is available, and into fixed windows otherwise.
func (e *Engine) Transcribe(ctx context.Context, path string) (Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.decoder == nil {
		return Result{}, errors.New("modelo no cargado")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	wave := sherpa.ReadWave(path)
	if wave == nil || len(wave.Samples) == 0 {
		return Result{}, fmt.Errorf("audio inválido o formato no soportado: %s", filepath.Base(path))
	}
	return e.transcribe(ctx, wave.Samples, wave.SampleRate)
}

// transcribe decodes every chunk of the audio and concatenates the texts.
func (e *Engine) transcribe(ctx context.Context, samples []float32, sampleRate int) (Result, error) {
	if e.decoder == nil {
		return Result{}, errors.New("modelo no cargado")
	}
	started := time.Now()
	defer func() {
		obs.RecordRTF("asr", obs.AudioSeconds(len(samples), sampleRate), time.Since(started).Seconds())
	}()
	var text, lang string
	for _, chunk := range e.chunks(samples, sampleRate) {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		out, l := e.decoder.Decode(sampleRate, chunk)
		if lang == "" {
			lang = l
		}
		if out != "" {
			if text != "" {
				text += " "
			}
			text += out
		}
	}
	if text == "" {
		return Result{}, errors.New("Whisper no devolvió resultado")
	}
	return Result{Text: text, Lang: lang}, nil
}

// chunks splits the audio to decode: by voice when the VAD model is loaded,
// in fixed windows of ChunkSeconds otherwise.
func (e *Engine) chunks(samples []float32, sampleRate int) [][]float32 {
	window := e.windowSamples(sampleRate)
	if e.segmenter != nil && e.model.Profile.VADModel != "" && sampleRate == vadSampleRate {
		if chunks := e.voiceChunks(samples, window); len(chunks) > 0 {
			return chunks
		}
	}
	return fixedChunks(samples, window)
}

// voiceChunks cuts the audio into the speech segments reported by the VAD.
func (e *Engine) voiceChunks(samples []float32, window int) [][]float32 {
	segments := e.segmenter.Segments(samples)
	chunks := make([][]float32, 0, len(segments))
	for _, s := range segments {
		if len(s.Samples) == 0 {
			continue
		}
		chunks = append(chunks, fixedChunks(s.Samples, window)...)
	}
	return chunks
}

// windowSamples is the size in samples of the Whisper training window.
func (e *Engine) windowSamples(sampleRate int) int {
	seconds := e.model.Profile.ChunkSeconds
	if seconds <= 0 {
		seconds = 30
	}
	return sampleRate * seconds
}

// fixedChunks cuts the samples into windows of the given size.
func fixedChunks(samples []float32, window int) [][]float32 {
	if window <= 0 {
		window = 16000 * 30
	}
	chunks := make([][]float32, 0, len(samples)/window+1)
	for start := 0; start < len(samples); start += window {
		end := start + window
		if end > len(samples) {
			end = len(samples)
		}
		chunks = append(chunks, samples[start:end])
	}
	return chunks
}

// sherpaDecoder decodes chunks with the Whisper recognizer.
type sherpaDecoder struct {
	rec *sherpa.OfflineRecognizer
}

func (d *sherpaDecoder) Decode(sampleRate int, samples []float32) (string, string) {
	if len(samples) == 0 {
		return "", ""
	}
	stream := sherpa.NewOfflineStream(d.rec)
	defer sherpa.DeleteOfflineStream(stream)
	stream.AcceptWaveform(sampleRate, samples)
	d.rec.Decode(stream)
	out := stream.GetResult()
	if out == nil {
		return "", ""
	}
	return out.Text, out.Lang
}

func findModelDir(root, id string) (string, error) {
	base := filepath.Join(root, id)
	var found string
	err := filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "turbo-tokens.txt" && d.Name() != "small-tokens.txt" {
			return nil
		}
		found = filepath.Dir(path)
		return filepath.SkipAll
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("tokens de Whisper no encontrados en %s", base)
	}
	return found, nil
}

func firstFile(dir, pattern string) string {
	matches, _ := filepath.Glob(filepath.Join(dir, pattern))
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}
