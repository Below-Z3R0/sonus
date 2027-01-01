package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Below-Z3R0/sonus/internal/wer"
)

// fakeTranscriber devuelve un texto fijo por par.
type fakeTranscriber struct {
	text string
	err  error
}

func (f fakeTranscriber) Transcribe(ctx context.Context, path string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.text, nil
}

// writeWAV escribe un WAV PCM16 mono de un segundo de silencio.
func writeWAV(t *testing.T, path string) {
	t.Helper()
	data := make([]byte, 16000*2)
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	buf.Write([]byte{0x40, 0x01, 0x00, 0x00})
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	buf.Write([]byte{0x10, 0x00, 0x00, 0x00})
	buf.Write([]byte{0x01, 0x00})             // PCM
	buf.Write([]byte{0x01, 0x00})             // mono
	buf.Write([]byte{0x80, 0x3e, 0x00, 0x00}) // 16000 Hz
	buf.Write([]byte{0x00, 0x7d, 0x00, 0x00}) // byte rate
	buf.Write([]byte{0x02, 0x00})             // block align
	buf.Write([]byte{0x10, 0x00})             // bits
	buf.WriteString("data")
	buf.Write([]byte{0x80, 0x3e, 0x00, 0x00})
	buf.Write(data)
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeCorpus arma un corpus con dos pares en un directorio temporal.
func writeCorpus(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "audio"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeWAV(t, filepath.Join(dir, "audio", "a.wav"))
	writeWAV(t, filepath.Join(dir, "audio", "b.wav"))
	manifest := "# id\treference\na\tHola, esto es una prueba\nb\tEl perro grande ladra fuerte\n"
	if err := os.WriteFile(filepath.Join(dir, "transcripts.tsv"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadCorpus(t *testing.T) {
	dir := writeCorpus(t)
	pairs, err := loadCorpus(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 2 {
		t.Fatalf("pairs = %d, want 2", len(pairs))
	}
	if pairs[0].ID != "a" || pairs[1].ID != "b" {
		t.Fatalf("ids = %q/%q, want a/b", pairs[0].ID, pairs[1].ID)
	}
	if pairs[0].Reference != "Hola, esto es una prueba" {
		t.Fatalf("reference = %q", pairs[0].Reference)
	}
}

func TestLoadCorpusMissingAudio(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "audio"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "transcripts.tsv"), []byte("a\thola\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCorpus(dir); err == nil {
		t.Fatal("esperaba error por audio faltante")
	}
}

func TestBenchReportsPerPairAndAggregate(t *testing.T) {
	dir := writeCorpus(t)
	pairs, err := loadCorpus(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep := bench("fake", fakeTranscriber{text: "hola esto es una prueba"}, pairs, 0)
	if len(rep.Pairs) != 2 {
		t.Fatalf("pairs = %d, want 2", len(rep.Pairs))
	}
	if rep.Pairs[0].Stats.Errors() != 0 {
		t.Fatalf("par a: errors = %d, want 0", rep.Pairs[0].Stats.Errors())
	}
	if rep.Pairs[1].Stats.Errors() != 5 {
		t.Fatalf("par b: errors = %d, want 5", rep.Pairs[1].Stats.Errors())
	}
	if rep.Pairs[1].Stats.Substitutions != 5 {
		t.Fatalf("par b: substitutions = %d, want 5", rep.Pairs[1].Stats.Substitutions)
	}
	if rep.Failed != 0 {
		t.Fatalf("failed = %d, want 0", rep.Failed)
	}
	if rep.Total.RefWords != 10 {
		t.Fatalf("ref words = %d, want 10", rep.Total.RefWords)
	}
	if rep.Total.Errors() != 5 {
		t.Fatalf("total errors = %d, want 5", rep.Total.Errors())
	}
	if rep.Total.Rate() != 5.0/10.0 {
		t.Fatalf("total rate = %v, want %v", rep.Total.Rate(), 5.0/10.0)
	}
}

func TestBenchCountsFailures(t *testing.T) {
	dir := writeCorpus(t)
	pairs, err := loadCorpus(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep := bench("fake", fakeTranscriber{err: os.ErrDeadlineExceeded}, pairs, 0)
	if rep.Failed != 2 {
		t.Fatalf("failed = %d, want 2", rep.Failed)
	}
	if rep.Pairs[0].Stats.RefWords != 0 {
		t.Fatalf("un par fallido no debe contar palabras: %+v", rep.Pairs[0].Stats)
	}
}

func TestAurisTranscriberEndToEnd(t *testing.T) {
	dir := writeCorpus(t)
	var gotField string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("multipart: %v", err)
		}
		file, _, err := r.FormFile("audio")
		if err != nil {
			t.Errorf("campo audio: %v", err)
		} else {
			defer file.Close()
			gotField = "audio"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"text": "hola esto es una prueba", "lang": "es"})
	}))
	defer srv.Close()

	client := &aurisTranscriber{base: srv.URL}
	text, err := client.Transcribe(context.Background(), filepath.Join(dir, "audio", "a.wav"))
	if err != nil {
		t.Fatal(err)
	}
	if text != "hola esto es una prueba" {
		t.Fatalf("text = %q", text)
	}
	if gotField != "audio" {
		t.Fatalf("el daemon no recibió el campo audio")
	}
}

func TestAurisTranscriberReportsHTTPErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "modelo no cargado", http.StatusBadRequest)
	}))
	defer srv.Close()
	dir := t.TempDir()
	audio := filepath.Join(dir, "a.wav")
	writeWAV(t, audio)
	client := &aurisTranscriber{base: srv.URL}
	if _, err := client.Transcribe(context.Background(), audio); err == nil {
		t.Fatal("esperaba error")
	} else if !strings.Contains(err.Error(), "400") {
		t.Fatalf("error = %v, esperaba el status", err)
	}
}

func TestReadWAVPCM16(t *testing.T) {
	pcm, err := readWAVPCM16("../../testdata/stream-es.wav")
	if err != nil {
		t.Fatal(err)
	}
	if len(pcm) == 0 || len(pcm)%2 != 0 {
		t.Fatalf("pcm = %d bytes", len(pcm))
	}
}

func TestReadWAVPCM16RejectsFloat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "float.wav")
	raw := []byte("RIFF")
	raw = append(raw, 0x24, 0x00, 0x00, 0x00)
	raw = append(raw, []byte("WAVEfmt ")...)
	raw = append(raw, 0x10, 0x00, 0x00, 0x00)
	raw = append(raw, 0x03, 0x00, 0x01, 0x00, 0x80, 0x3e, 0x00, 0x00)
	raw = append(raw, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00)
	raw = append(raw, 0x20, 0x00)
	raw = append(raw, []byte("data")...)
	raw = append(raw, 0x00, 0x00, 0x00, 0x00)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readWAVPCM16(path); err == nil {
		t.Fatal("esperaba error con WAV float")
	}
}

func TestWERScoreMatchesPackage(t *testing.T) {
	st := wer.Compare("Hola, esto es una", "hola esto es una prueba")
	if st.Insertions != 1 {
		t.Fatalf("insertions = %d, want 1", st.Insertions)
	}
}

func TestParseRunArgsAcceptsFlagsAfterPositional(t *testing.T) {
	opts, err := parseRunArgs([]string{"/corpus", "--backend", "both", "--limit", "7", "--timeout", "30s"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.dir != "/corpus" {
		t.Fatalf("dir = %q, want /corpus", opts.dir)
	}
	if opts.backend != "both" {
		t.Fatalf("backend = %q, want both", opts.backend)
	}
	if opts.limit != 7 {
		t.Fatalf("limit = %d, want 7", opts.limit)
	}
	if opts.timeout != 30*time.Second {
		t.Fatalf("timeout = %v, want 30s", opts.timeout)
	}
}

func TestParseRunArgsRequiresOnePositional(t *testing.T) {
	if _, err := parseRunArgs([]string{}); err == nil {
		t.Fatal("esperaba error sin directorio")
	}
	if _, err := parseRunArgs([]string{"/a", "/b"}); err == nil {
		t.Fatal("esperaba error con dos directorios")
	}
}
