// Command werbench mide el WER de un corpus contra streamd o aurisd.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Below-Z3R0/sonus/internal/cliutil"
	"github.com/Below-Z3R0/sonus/internal/wer"
)

const version = "0.1.0"

// Layout del corpus: <dir>/transcripts.tsv y <dir>/audio/<id>.wav.
const (
	transcriptsName = "transcripts.tsv"
	audioDirName    = "audio"
)

// pair es un audio con su transcripción de referencia.
type pair struct {
	ID        string
	Audio     string
	Reference string
}

// transcriber transcribe un archivo de audio y devuelve el texto.
type transcriber interface {
	Transcribe(ctx context.Context, audioPath string) (string, error)
}

// pairResult es el resultado de comparar un par con su hipótesis.
type pairResult struct {
	ID    string    `json:"id"`
	Stats wer.Stats `json:"stats"`
	Hyp   string    `json:"hypothesis"`
	Error string    `json:"error,omitempty"`
}

// report es el resultado de una corrida completa.
type report struct {
	Backend string       `json:"backend"`
	Total   wer.Stats    `json:"total"`
	Macro   float64      `json:"macro_wer"`
	Pairs   []pairResult `json:"pairs"`
	Failed  int          `json:"failed"`
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	var err error
	switch os.Args[1] {
	case "version":
		fmt.Println(version)
	case "run":
		err = runCmd(os.Args[2:])
	default:
		usage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "werbench version|run <dir> [--backend auris|stream|both] [--url URL] [--auris-url URL] [--stream-url URL] [--limit N] [--timeout DUR] [--json FILE]")
}

// runOpts son las opciones de la corrida, ya parseadas.
type runOpts struct {
	dir       string
	backend   string
	aurisURL  string
	streamURL string
	limit     int
	timeout   time.Duration
	jsonOut   string
}

// parseRunArgs parsea los argumentos de "werbench run".
func parseRunArgs(args []string) (runOpts, error) {
	var opts runOpts
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	backend := fs.String("backend", "stream", "auris|stream|both")
	aurisURL := fs.String("auris-url", envOr("SONUS_ASR_URL", "http://127.0.0.1:9101"), "aurisd base URL")
	streamURL := fs.String("stream-url", envOr("SONUS_STREAM_URL", "http://127.0.0.1:9103"), "streamd base URL")
	limit := fs.Int("limit", 0, "máximo de pares a evaluar (0 = todos)")
	timeout := fs.Duration("timeout", 2*time.Minute, "timeout por par")
	jsonOut := fs.String("json", "", "archivo JSON con el detalle por par")
	fs.Usage = usage
	// SplitFlags separa flags de posicionales: el flag package corta en el primero.
	flags, positional := cliutil.SplitFlags(args, map[string]bool{
		"--backend": true, "-backend": true,
		"--auris-url": true, "-auris-url": true,
		"--stream-url": true, "-stream-url": true,
		"--limit": true, "-limit": true,
		"--timeout": true, "-timeout": true,
		"--json": true, "-json": true,
	})
	if err := fs.Parse(flags); err != nil {
		return opts, err
	}
	if len(positional) != 1 {
		return opts, fmt.Errorf("uso: werbench run <dir> [flags]")
	}
	opts = runOpts{
		dir:       positional[0],
		backend:   *backend,
		aurisURL:  *aurisURL,
		streamURL: *streamURL,
		limit:     *limit,
		timeout:   *timeout,
		jsonOut:   *jsonOut,
	}
	return opts, nil
}

// runCmd orchestra la corrida: carga el corpus, transcribe y reporta.
func runCmd(args []string) error {
	opts, err := parseRunArgs(args)
	if err != nil {
		return err
	}
	dir := opts.dir

	pairs, err := loadCorpus(dir)
	if err != nil {
		return err
	}
	if opts.limit > 0 && opts.limit < len(pairs) {
		pairs = pairs[:opts.limit]
	}
	if len(pairs) == 0 {
		return fmt.Errorf("el corpus %s no tiene pares", dir)
	}

	backends, err := resolveBackends(opts.backend, opts.aurisURL, opts.streamURL)
	if err != nil {
		return err
	}
	for _, b := range backends {
		rep := bench(b.name, b.client, pairs, opts.timeout)
		printReport(os.Stdout, rep)
		if opts.jsonOut != "" {
			if err := writeJSON(opts.jsonOut, rep); err != nil {
				return err
			}
		}
	}
	return nil
}

// backendEs una implementación de transcriber con su nombre.
type backendEs struct {
	name   string
	client transcriber
}

// resolveBackends arma los transcriber según el flag --backend.
func resolveBackends(name, aurisURL, streamURL string) ([]backendEs, error) {
	switch name {
	case "auris":
		return []backendEs{{name: "auris", client: &aurisTranscriber{base: aurisURL}}}, nil
	case "stream":
		return []backendEs{{name: "stream", client: &streamTranscriber{base: streamURL}}}, nil
	case "both":
		return []backendEs{
			{name: "stream", client: &streamTranscriber{base: streamURL}},
			{name: "auris", client: &aurisTranscriber{base: aurisURL}},
		}, nil
	default:
		return nil, fmt.Errorf("backend inválido: %s (auris|stream|both)", name)
	}
}

// bench transcribe cada par y calcula el WER por par y el agregado.
func bench(name string, client transcriber, pairs []pair, timeout time.Duration) report {
	rep := report{Backend: name}
	all := make([]wer.Stats, 0, len(pairs))
	for _, p := range pairs {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		hyp, err := client.Transcribe(ctx, p.Audio)
		cancel()
		res := pairResult{ID: p.ID}
		if err != nil {
			res.Error = err.Error()
			rep.Failed++
		} else {
			res.Hyp = hyp
			res.Stats = wer.Compare(p.Reference, hyp)
			all = append(all, res.Stats)
		}
		rep.Pairs = append(rep.Pairs, res)
	}
	rep.Total = wer.Total(all)
	if len(all) > 0 {
		var sum float64
		for _, s := range all {
			sum += s.Rate()
		}
		rep.Macro = sum / float64(len(all))
	}
	return rep
}

// printReport escribe el detalle por par y el agregado.
func printReport(out *os.File, rep report) {
	fmt.Fprintf(out, "backend: %s\n", rep.Backend)
	fmt.Fprintf(out, "%-8s %8s %6s %6s %6s %6s  %s\n", "ID", "WER", "SUB", "DEL", "INS", "REFW", "TRANSCRIPCIÓN")
	for _, p := range rep.Pairs {
		if p.Error != "" {
			fmt.Fprintf(out, "%-8s %8s %6s %6s %6s %6s  error: %s\n", p.ID, "-", "-", "-", "-", "-", p.Error)
			continue
		}
		fmt.Fprintf(out, "%-8s %7.2f%% %6d %6d %6d %6d  %s\n",
			p.ID, p.Stats.Rate()*100, p.Stats.Substitutions, p.Stats.Deletions, p.Stats.Insertions, p.Stats.RefWords, p.Hyp)
	}
	fmt.Fprintf(out, "aggregate: wer=%.4f (%d/%d) macro=%.4f pairs=%d failed=%d\n",
		rep.Total.Rate(), rep.Total.Errors(), rep.Total.RefWords, rep.Macro, len(rep.Pairs), rep.Failed)
	if worst := worstPairs(rep, 5); len(worst) > 0 {
		fmt.Fprintf(out, "peores: %s\n", worst)
	}
}

// worstPairs devuelve los IDs con peor WER, de mayor a menor.
func worstPairs(rep report, n int) []string {
	type scored struct {
		id   string
		rate float64
	}
	rows := make([]scored, 0, len(rep.Pairs))
	for _, p := range rep.Pairs {
		if p.Error != "" {
			continue
		}
		rows = append(rows, scored{id: p.ID, rate: p.Stats.Rate()})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].rate > rows[j].rate })
	if len(rows) > n {
		rows = rows[:n]
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, fmt.Sprintf("%s=%.2f%%", r.id, r.rate*100))
	}
	return out
}

// writeJSON guarda el detalle de la corrida.
func writeJSON(path string, rep report) error {
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// loadCorpus lee los pares del directorio del corpus.
func loadCorpus(dir string) ([]pair, error) {
	tsv := filepath.Join(dir, transcriptsName)
	raw, err := os.ReadFile(tsv)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer %s: %w", tsv, err)
	}
	audioDir := filepath.Join(dir, audioDirName)
	var pairs []pair
	for i, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			return nil, fmt.Errorf("%s:%d: se esperaba id<TAB>referencia", tsv, i+1)
		}
		id := strings.TrimSpace(parts[0])
		ref := strings.TrimSpace(strings.Join(parts[1:], "\t"))
		if id == "" {
			return nil, fmt.Errorf("%s:%d: id vacío", tsv, i+1)
		}
		audio := filepath.Join(audioDir, id+".wav")
		if _, err := os.Stat(audio); err != nil {
			return nil, fmt.Errorf("falta el audio %s", audio)
		}
		pairs = append(pairs, pair{ID: id, Audio: audio, Reference: ref})
	}
	return pairs, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
