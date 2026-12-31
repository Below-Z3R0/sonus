package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// liveGate habilita los tests contra los daemons reales.
//
//	SONUS_MCP_LIVE=1 go test ./cmd/sonus-mcp -run TestToolsLive -v
//
// Las URLs de los daemons salen de SONUS_MCP_AURIS_URL, SONUS_MCP_VOX_URL y
// SONUS_MCP_STREAM_URL; si no están, se usan las de loopback por defecto.
const liveGate = "SONUS_MCP_LIVE"

func liveDaemon(name, envKey, fallback string) *daemon {
	base := fallback
	if v := os.Getenv(envKey); v != "" {
		base = v
	}
	return &daemon{name: name, base: base, http: &http.Client{Timeout: 10 * time.Minute}, paths: newPathMap()}
}

// liveClient abre una sesión MCP sobre transporte in-memory contra los daemons reales.
func liveClient(t *testing.T) *mcp.ClientSession {
	t.Helper()
	vox := liveDaemon("vox", "SONUS_MCP_VOX_URL", "http://127.0.0.1:9102")
	auris := liveDaemon("auris", "SONUS_MCP_AURIS_URL", "http://127.0.0.1:9101")
	stream := liveDaemon("stream", "SONUS_MCP_STREAM_URL", "http://127.0.0.1:9103")
	srv := newServer(vox, auris, stream, false)

	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
	cs, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// callTool llama a una tool y exige que no devuelva error.
func callTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	text, isErr := callToolRaw(t, cs, name, args)
	if isErr {
		t.Fatalf("%s: la tool devolvió error: %s", name, text)
	}
	return text
}

// callToolRaw llama a una tool y devuelve el texto con el flag de error.
func callToolRaw(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(res.Content) == 0 {
		t.Fatalf("%s: respuesta sin contenido", name)
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("%s: contenido inesperado: %#v", name, res.Content[0])
	}
	return text.Text, res.IsError
}

// TestToolsLive ejercita las tools de lectura contra los daemons reales.
func TestToolsLive(t *testing.T) {
	if os.Getenv(liveGate) == "" {
		t.Skip(liveGate + " no configurado: se necesitan los daemons reales")
	}
	cs := liveClient(t)

	for _, name := range []string{"vox_status", "auris_status", "stream_status"} {
		body := callTool(t, cs, name, map[string]any{})
		var st struct {
			Service string `json:"service"`
			State   string `json:"state"`
		}
		if err := json.Unmarshal([]byte(body), &st); err != nil {
			t.Fatalf("%s: respuesta no JSON: %v (%s)", name, err, body)
		}
		if st.Service == "" || st.State == "" {
			t.Fatalf("%s: estado incompleto: %s", name, body)
		}
	}

	for _, name := range []string{"vox_doctor", "auris_doctor", "stream_doctor"} {
		body := callTool(t, cs, name, map[string]any{})
		var doc struct {
			Service string `json:"service"`
			FreeMB  int64  `json:"free_mb"`
		}
		if err := json.Unmarshal([]byte(body), &doc); err != nil {
			t.Fatalf("%s: respuesta no JSON: %v (%s)", name, err, body)
		}
		if doc.Service == "" {
			t.Fatalf("%s: doctor sin servicio: %s", name, body)
		}
	}

	for _, name := range []string{"vox_models", "auris_models", "stream_models"} {
		body := callTool(t, cs, name, map[string]any{})
		var models []struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal([]byte(body), &models); err != nil {
			t.Fatalf("%s: respuesta no JSON: %v (%s)", name, err, body)
		}
		if len(models) == 0 {
			t.Fatalf("%s: catálogo vacío", name)
		}
	}

	for _, name := range []string{"vox_jobs", "auris_jobs"} {
		body := callTool(t, cs, name, map[string]any{})
		var jobs []any
		if err := json.Unmarshal([]byte(body), &jobs); err != nil {
			t.Fatalf("%s: respuesta no JSON: %v (%s)", name, err, body)
		}
	}

	// Un id inexistente tiene que ser un error de la tool, no un JSON vacío.
	text, isErr := callToolRaw(t, cs, "vox_job", map[string]any{"id": "no-existe"})
	if !isErr {
		t.Fatalf("vox_job con id inexistente devolvió OK: %s", text)
	}
}

// TestToolsLiveASR ejercita la transcripción contra un aurisd con modelo cargado.
//
//	SONUS_MCP_LIVE=1 SONUS_MCP_ASR_MODEL=whisper-small-onnx \
//	  go test ./cmd/sonus-mcp -run TestToolsLiveASR -v
func TestToolsLiveASR(t *testing.T) {
	if os.Getenv(liveGate) == "" {
		t.Skip(liveGate + " no configurado: se necesitan los daemons reales")
	}
	asr := os.Getenv("SONUS_MCP_ASR_MODEL")
	if asr == "" {
		t.Skip("SONUS_MCP_ASR_MODEL no configurado: la transcripción necesita un modelo concreto")
	}
	cs := liveClient(t)

	callTool(t, cs, "auris_load", map[string]any{"model": asr})
	body := callTool(t, cs, "auris_status", map[string]any{})
	if !strings.Contains(body, `"state":"ready"`) {
		t.Fatalf("auris no quedó ready: %s", body)
	}

	fixture := os.Getenv("SONUS_MCP_AUDIO")
	if fixture == "" {
		fixture = "../../testdata/stream-es.wav"
	}
	body = callTool(t, cs, "auris_transcribe", map[string]any{"path": fixture})
	var tr struct {
		Text string `json:"text"`
		Lang string `json:"lang"`
	}
	if err := json.Unmarshal([]byte(body), &tr); err != nil {
		t.Fatalf("transcribe: respuesta no JSON: %v (%s)", err, body)
	}
	if tr.Text == "" {
		t.Fatalf("transcribe devolvió texto vacío: %s", body)
	}
	t.Logf("auris_transcribe WAV: %q lang=%q", tr.Text, tr.Lang)

	// El mismo audio en MP3 tiene que pasar por la conversión compartida.
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		mp3 := filepath.Join(t.TempDir(), "audio.mp3")
		cmd := exec.Command("ffmpeg", "-nostdin", "-y", "-i", fixture, "-b:a", "32k", mp3)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg mp3: %v: %s", err, out)
		}
		body = callTool(t, cs, "auris_transcribe", map[string]any{"path": mp3})
		var tr2 struct {
			Text string `json:"text"`
			Lang string `json:"lang"`
		}
		if err := json.Unmarshal([]byte(body), &tr2); err != nil {
			t.Fatalf("transcribe mp3: respuesta no JSON: %v (%s)", err, body)
		}
		if tr2.Text == "" {
			t.Fatalf("transcribe mp3 devolvió texto vacío: %s", body)
		}
		t.Logf("auris_transcribe MP3: %q lang=%q", tr2.Text, tr2.Lang)
	}

	callTool(t, cs, "auris_unload", map[string]any{})
	body = callTool(t, cs, "auris_status", map[string]any{})
	if !strings.Contains(body, `"state":"not_loaded"`) {
		t.Fatalf("auris no quedó descargado: %s", body)
	}
}

// TestToolsLiveTTS ejercita la síntesis contra un voxd con modelo cargado.
//
//	SONUS_MCP_LIVE=1 SONUS_MCP_TTS_MODEL=kokoro-82m-onnx \
//	  go test ./cmd/sonus-mcp -run TestToolsLiveTTS -v
func TestToolsLiveTTS(t *testing.T) {
	if os.Getenv(liveGate) == "" {
		t.Skip(liveGate + " no configurado: se necesitan los daemons reales")
	}
	tts := os.Getenv("SONUS_MCP_TTS_MODEL")
	if tts == "" {
		t.Skip("SONUS_MCP_TTS_MODEL no configurado: la síntesis necesita un modelo concreto")
	}
	cs := liveClient(t)

	callTool(t, cs, "vox_load", map[string]any{"model": tts})
	body := callTool(t, cs, "vox_status", map[string]any{})
	if !strings.Contains(body, `"state":"ready"`) {
		t.Fatalf("vox no quedó ready: %s", body)
	}

	body = callTool(t, cs, "vox_speak", map[string]any{"text": "Hola, esto es una prueba.", "lang": "es"})
	var job struct {
		JobID string `json:"job_id"`
	}
	if err := json.Unmarshal([]byte(body), &job); err != nil {
		t.Fatalf("vox_speak: respuesta no JSON: %v (%s)", err, body)
	}
	if job.JobID == "" {
		t.Fatalf("vox_speak sin job_id: %s", body)
	}

	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		body = callTool(t, cs, "vox_job", map[string]any{"id": job.JobID})
		if strings.Contains(body, `"state":"done"`) {
			break
		}
		if strings.Contains(body, `"state":"failed"`) {
			t.Fatalf("el job de TTS falló: %s", body)
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !strings.Contains(body, `"state":"done"`) {
		t.Fatalf("el job de TTS no terminó: %s", body)
	}
	t.Logf("vox_job: %s", body)

	callTool(t, cs, "vox_unload", map[string]any{})
	body = callTool(t, cs, "vox_status", map[string]any{})
	if !strings.Contains(body, `"state":"not_loaded"`) {
		t.Fatalf("vox no quedó descargado: %s", body)
	}
}
