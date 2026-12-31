package obs

import "sync"

// RTFStats resume la relación entre el tiempo de audio y el de procesamiento.
type RTFStats struct {
	Count                  int     `json:"count"`
	Mean                   float64 `json:"mean"`
	Min                    float64 `json:"min"`
	Max                    float64 `json:"max"`
	Aggregate              float64 `json:"aggregate"`
	AudioSecondsTotal      float64 `json:"audio_seconds_total"`
	ProcessingSecondsTotal float64 `json:"processing_seconds_total"`
}

// RTFReport agrupa el RTF global y el RTF por tipo de operación.
type RTFReport struct {
	Overall RTFStats            `json:"overall"`
	ByKind  map[string]RTFStats `json:"by_kind"`
}

// rtfAccum acumula los RTF de un conjunto de operaciones.
type rtfAccum struct {
	count      int
	sum        float64
	min        float64
	max        float64
	audio      float64
	processing float64
}

// add suma una operación al acumulador y devuelve si la operación fue válida.
func (a *rtfAccum) add(audioSeconds, processingSeconds float64) bool {
	ratio := RTF(audioSeconds, processingSeconds)
	if ratio <= 0 {
		return false
	}
	a.count++
	a.sum += ratio
	if a.count == 1 || ratio < a.min {
		a.min = ratio
	}
	if a.count == 1 || ratio > a.max {
		a.max = ratio
	}
	a.audio += audioSeconds
	a.processing += processingSeconds
	return true
}

// merge suma otro acumulador al actual.
func (a *rtfAccum) merge(other *rtfAccum) {
	if other.count == 0 {
		return
	}
	if a.count == 0 || other.min < a.min {
		a.min = other.min
	}
	if a.count == 0 || other.max > a.max {
		a.max = other.max
	}
	a.count += other.count
	a.sum += other.sum
	a.audio += other.audio
	a.processing += other.processing
}

// stats calcula el resumen del acumulador.
func (a *rtfAccum) stats() RTFStats {
	out := RTFStats{
		Count:                  a.count,
		Min:                    finiteOrZero(a.min),
		Max:                    finiteOrZero(a.max),
		AudioSecondsTotal:      finiteOrZero(a.audio),
		ProcessingSecondsTotal: finiteOrZero(a.processing),
	}
	if a.count > 0 {
		out.Mean = finiteOrZero(a.sum / float64(a.count))
	}
	if a.processing > 0 {
		out.Aggregate = finiteOrZero(a.audio / a.processing)
	}
	return out
}

// rtfStore acumula los RTF por tipo de operación.
type rtfStore struct {
	mu     sync.Mutex
	byKind map[string]*rtfAccum
}

var rtf = &rtfStore{byKind: map[string]*rtfAccum{}}

// record guarda el RTF de una operación de voz.
func (s *rtfStore) record(kind string, audioSeconds, processingSeconds float64) {
	if kind == "" {
		kind = "unknown"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.byKind[kind]
	if !ok {
		acc = &rtfAccum{}
	}
	if !acc.add(audioSeconds, processingSeconds) {
		return
	}
	s.byKind[kind] = acc
}

// reset vacía el registro de RTF sin reemplazar el puntero global.
func (s *rtfStore) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byKind = map[string]*rtfAccum{}
}

// snapshot devuelve el RTF global y el RTF por tipo de operación.
func (s *rtfStore) snapshot() RTFReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := RTFReport{ByKind: make(map[string]RTFStats, len(s.byKind))}
	var all rtfAccum
	for kind, acc := range s.byKind {
		if acc.count == 0 {
			continue
		}
		out.ByKind[kind] = acc.stats()
		all.merge(acc)
	}
	out.Overall = all.stats()
	return out
}

// RecordRTF registra el RTF de una operación de voz: tiempo de audio sobre
// tiempo de procesamiento. Un valor menor que 1 es más rápido que en vivo.
func RecordRTF(kind string, audioSeconds, processingSeconds float64) {
	rtf.record(kind, audioSeconds, processingSeconds)
}

// RTF divide el tiempo de audio por el tiempo de procesamiento. Los valores no
// finitos y los no positivos devuelven 0: NaN e Inf no son JSON válidos y
// romperían el marshal de todo /v1/metrics.
func RTF(audioSeconds, processingSeconds float64) float64 {
	if !isFinite(audioSeconds) || !isFinite(processingSeconds) {
		return 0
	}
	if audioSeconds <= 0 || processingSeconds <= 0 {
		return 0
	}
	ratio := audioSeconds / processingSeconds
	if !isFinite(ratio) {
		return 0
	}
	return ratio
}

// AudioSeconds convierte una cantidad de samples a segundos de audio.
func AudioSeconds(samples, sampleRate int) float64 {
	if samples <= 0 || sampleRate <= 0 {
		return 0
	}
	return float64(samples) / float64(sampleRate)
}
