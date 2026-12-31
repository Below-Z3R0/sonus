package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// aurisTranscriber transcribe contra aurisd por HTTP multipart.
type aurisTranscriber struct {
	base   string
	client *http.Client
}

// Transcribe manda el WAV a aurisd y devuelve el texto.
func (t *aurisTranscriber) Transcribe(ctx context.Context, audioPath string) (string, error) {
	body, contentType, err := audioMultipart(audioPath)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(t.base, "/")+"/v1/transcribe", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", contentType)
	client := t.client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("auris: %s: %s", resp.Status, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Text string `json:"text"`
		Lang string `json:"lang"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("auris: respuesta inválida: %w", err)
	}
	return out.Text, nil
}

// audioMultipart arma el body multipart con el campo audio.
func audioMultipart(path string) ([]byte, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("audio", filepath.Base(path))
	if err != nil {
		return nil, "", err
	}
	if _, err := io.Copy(part, f); err != nil {
		return nil, "", err
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return body.Bytes(), mw.FormDataContentType(), nil
}

// streamTranscriber transcribe contra streamd por WebSocket.
type streamTranscriber struct {
	base string
}

// Transcribe manda el PCM16 del WAV por el WebSocket y junta los finales.
func (t *streamTranscriber) Transcribe(ctx context.Context, audioPath string) (string, error) {
	pcm, err := readWAVPCM16(audioPath)
	if err != nil {
		return "", err
	}
	url := strings.TrimRight(t.base, "/") + "/v1/stream"
	if strings.HasPrefix(url, "http://") {
		url = "ws://" + strings.TrimPrefix(url, "http://")
	} else if strings.HasPrefix(url, "https://") {
		url = "wss://" + strings.TrimPrefix(url, "https://")
	}
	c, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return "", err
	}
	defer c.CloseNow()

	chunk := 3200 // 100 ms de PCM16 mono a 16 kHz
	for start := 0; start < len(pcm); start += chunk {
		end := start + chunk
		if end > len(pcm) {
			end = len(pcm)
		}
		if err := c.Write(ctx, websocket.MessageBinary, pcm[start:end]); err != nil {
			return "", err
		}
	}
	if err := c.Write(ctx, websocket.MessageText, []byte("done")); err != nil {
		return "", err
	}

	var finals []string
	for {
		typ, data, err := c.Read(ctx)
		if err != nil {
			break
		}
		if typ != websocket.MessageText {
			continue
		}
		var m struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		if m.Type == "final" && strings.TrimSpace(m.Text) != "" {
			finals = append(finals, strings.TrimSpace(m.Text))
		}
	}
	if len(finals) == 0 {
		return "", fmt.Errorf("stream: no se recibió un mensaje final")
	}
	return strings.Join(finals, " "), nil
}

// readWAVPCM16 devuelve el bloque de datos PCM16 de un WAV RIFF.
func readWAVPCM16(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 12 || string(raw[:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%s no es un WAV RIFF", filepath.Base(path))
	}
	var format uint16
	var channels, bits int
	var data []byte
	for pos := 12; pos+8 <= len(raw); {
		id := string(raw[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
		body := raw[pos+8:]
		if len(body) < size {
			size = len(body)
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, fmt.Errorf("%s: chunk fmt inválido", filepath.Base(path))
			}
			format = binary.LittleEndian.Uint16(body[0:2])
			channels = int(binary.LittleEndian.Uint16(body[2:4]))
			bits = int(binary.LittleEndian.Uint16(body[14:16]))
		case "data":
			data = body[:size]
		}
		pos += 8 + size + size%2
	}
	if format != 1 {
		return nil, fmt.Errorf("%s: solo se admite PCM16 (format=%d)", filepath.Base(path), format)
	}
	if bits != 16 {
		return nil, fmt.Errorf("%s: solo se admite PCM16 (bits=%d)", filepath.Base(path), bits)
	}
	if channels != 1 {
		return nil, fmt.Errorf("%s: solo se admite mono (channels=%d)", filepath.Base(path), channels)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%s: sin datos de audio", filepath.Base(path))
	}
	return data, nil
}
