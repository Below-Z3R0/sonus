// Package audioformat converts audio files into the WAV PCM format the ASR daemons read.
package audioformat

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Whisper expects 16 kHz mono PCM.
const (
	SampleRate = "16000"
	Channels   = "1"
)

// Convert returns the path of a WAV file ready for the ASR daemons.
// A WAV input is returned as is; any other format is converted with ffmpeg into
// a temporary file outside the data volume. The cleanup removes that temporary
// file and the caller must always call it.
func Convert(path string) (string, func(), error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", func() {}, err
	}
	if info.IsDir() {
		return "", func() {}, fmt.Errorf("no es un archivo de audio: %s", path)
	}
	if strings.EqualFold(filepath.Ext(path), ".wav") {
		return path, func() {}, nil
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", func() {}, fmt.Errorf("ffmpeg no está instalado: no se puede convertir %s", filepath.Ext(path))
	}
	tmp, err := os.CreateTemp("", "sonus-*.wav")
	if err != nil {
		return "", func() {}, err
	}
	name := tmp.Name()
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return "", func() {}, err
	}
	cmd := exec.Command(bin, "-nostdin", "-y", "-i", path,
		"-ar", SampleRate, "-ac", Channels, "-c:a", "pcm_s16le", "-f", "wav", name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		os.Remove(name)
		return "", func() {}, fmt.Errorf("ffmpeg: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return name, func() { os.Remove(name) }, nil
}
