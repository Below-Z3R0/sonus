package audioformat

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func hasFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg no está instalado: no se puede probar la conversión")
	}
}

// writeWAV escribe un WAV PCM 16 kHz mono de un segundo de silencio.
func writeWAV(t *testing.T, path string) {
	t.Helper()
	const rate, ch, bits = 16000, 1, 16
	samples := rate * ch * bits / 8
	data := make([]byte, samples)
	buf := make([]byte, 0, 44+len(data))
	put32 := func(v uint32) {
		buf = append(buf, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
	}
	put16 := func(v uint16) {
		buf = append(buf, byte(v), byte(v>>8))
	}
	buf = append(buf, "RIFF"...)
	put32(uint32(36 + len(data)))
	buf = append(buf, "WAVEfmt "...)
	put32(16)
	put16(1)
	put16(ch)
	put32(rate)
	put32(rate * ch * bits / 8)
	put16(ch * bits / 8)
	put16(bits)
	buf = append(buf, "data"...)
	put32(uint32(len(data)))
	buf = append(buf, data...)
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConvertKeepsWAV(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "audio.wav")
	writeWAV(t, src)

	out, cleanup, err := Convert(src)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if out != src {
		t.Fatalf("un WAV no debe convertirse: %s", out)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}
}

func TestConvertMissingFile(t *testing.T) {
	_, cleanup, err := Convert(filepath.Join(t.TempDir(), "nope.mp3"))
	if err == nil {
		cleanup()
		t.Fatal("se esperaba un error con un archivo inexistente")
	}
}

func TestConvertDirectory(t *testing.T) {
	_, cleanup, err := Convert(t.TempDir())
	if err == nil {
		cleanup()
		t.Fatal("se esperaba un error con un directorio")
	}
}

func TestConvertMP3(t *testing.T) {
	hasFFmpeg(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "audio.wav")
	writeWAV(t, src)
	mp3 := filepath.Join(dir, "audio.mp3")
	cmd := exec.Command("ffmpeg", "-nostdin", "-y", "-i", src, "-b:a", "32k", mp3)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg mp3: %v: %s", err, out)
	}

	out, cleanup, err := Convert(mp3)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(out) != ".wav" {
		t.Fatalf("la salida no es WAV: %s", out)
	}
	if out == mp3 {
		t.Fatal("el MP3 no debe devolverse tal cual")
	}
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("el WAV convertido está vacío")
	}
	cleanup()
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("el temporal no se limpió")
	}
}

// El temporal no puede quedar en el volumen de datos.
func TestConvertTempOutsideData(t *testing.T) {
	hasFFmpeg(t)
	data := t.TempDir()
	t.Setenv("TMPDIR", data)
	src := filepath.Join(t.TempDir(), "audio.wav")
	writeWAV(t, src)
	mp3 := filepath.Join(t.TempDir(), "audio.mp3")
	cmd := exec.Command("ffmpeg", "-nostdin", "-y", "-i", src, mp3)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg mp3: %v: %s", err, out)
	}

	out, cleanup, err := Convert(mp3)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if filepath.Dir(out) != data {
		t.Fatalf("el temporal quedó fuera de TMPDIR: %s", out)
	}
}
