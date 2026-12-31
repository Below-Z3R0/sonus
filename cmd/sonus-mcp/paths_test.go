package main

import "testing"

func TestPathMapDisabledWithoutHostRoots(t *testing.T) {
	p := pathMap{mediaMount: "/media", outputMount: "/output"}
	if _, ok := p.toContainer("/home/u/Media/a.mp3"); ok {
		t.Fatal("sin host root no debe traducir")
	}
	if got := p.translateOutput([]byte(`{"path":"/output/a.wav"}`)); string(got) != `{"path":"/output/a.wav"}` {
		t.Fatalf("payload alterado: %s", got)
	}
}

func TestPathMapToContainer(t *testing.T) {
	p := pathMap{mediaHost: "/home/u/Media", mediaMount: "/media", outputHost: "/home/u/Services/sonus/output", outputMount: "/output"}
	got, ok := p.toContainer("/home/u/Media/a.mp3")
	if !ok || got != "/media/a.mp3" {
		t.Fatalf("media: %q %v", got, ok)
	}
	got, ok = p.toContainer("/home/u/Services/sonus/output/tts.wav")
	if !ok || got != "/output/tts.wav" {
		t.Fatalf("output: %q %v", got, ok)
	}
	if _, ok := p.toContainer("/etc/passwd"); ok {
		t.Fatal("un path fuera de las raíces no debe traducirse")
	}
}

func TestPathMapToHost(t *testing.T) {
	p := pathMap{mediaHost: "/home/u/Media", mediaMount: "/media", outputHost: "/home/u/Services/sonus/output", outputMount: "/output"}
	got, ok := p.toHost("/output/tts.wav")
	if !ok || got != "/home/u/Services/sonus/output/tts.wav" {
		t.Fatalf("output: %q %v", got, ok)
	}
}

func TestPathMapResolve(t *testing.T) {
	dir := t.TempDir()
	p := pathMap{}
	got, err := p.resolve(dir + "/a.wav")
	if err != nil {
		t.Fatal(err)
	}
	if got != dir+"/a.wav" {
		t.Fatalf("ruta inesperada: %q", got)
	}
	if _, err := p.resolve(dir + "/nope.wav"); err == nil {
		t.Fatal("se esperaba un error con un archivo inexistente")
	}
}

func TestPathMapTranslateOutputJSON(t *testing.T) {
	p := pathMap{outputHost: "/home/u/Services/sonus/output", outputMount: "/output"}
	raw := []byte(`{"id":"j1","result":{"path":"/output/tts-x.wav","bytes":12}}`)
	got := p.translateOutput(raw)
	want := `{"id":"j1","result":{"bytes":12,"path":"/home/u/Services/sonus/output/tts-x.wav"}}`
	if string(got) != want {
		t.Fatalf("payload: %s", got)
	}
}
