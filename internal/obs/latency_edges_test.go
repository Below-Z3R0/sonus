package obs

import (
	"math"
	"testing"
)

// TestPercentileConPFueraDeRango cubre los bordes del percentil: 0, 100, por
// encima de 100 y negativo sobre una serie ordenada.
func TestPercentileConPFueraDeRango(t *testing.T) {
	sorted := []float64{1, 2, 3, 4, 5}
	cases := []struct {
		p    float64
		want float64
	}{
		{p: 0, want: 1},
		{p: 50, want: 3},
		{p: 100, want: 5},
		{p: 150, want: 5},
		{p: -10, want: 1},
	}
	for _, c := range cases {
		if got := percentile(sorted, c.p); got != c.want {
			t.Errorf("percentile(p=%v) = %v, se esperaba %v", c.p, got, c.want)
		}
	}
}

// TestPercentileConUnSoloElemento cubre la serie de un elemento: cualquier
// percentil tiene que devolver ese elemento.
func TestPercentileConUnSoloElemento(t *testing.T) {
	for _, p := range []float64{0, 50, 95, 100} {
		if got := percentile([]float64{42}, p); got != 42 {
			t.Errorf("percentile(p=%v) = %v, se esperaba 42", p, got)
		}
	}
}

// TestVentanaVaciaNoDevuelveNaN cubre el snapshot de una ruta que aún no
// recibió ninguna muestra.
func TestVentanaVaciaNoDevuelveNaN(t *testing.T) {
	w := &window{}
	st := w.stats()
	if st.Count != 0 || st.P50MS != 0 || st.P95MS != 0 || st.MaxMS != 0 || st.MeanMS != 0 {
		t.Fatalf("stats = %#v", st)
	}
}

// TestLatenciaRechazaDuracionesNaN falla cuando una duración NaN entra en la
// ventana: el percentil y el promedio quedan envenenados para siempre.
func TestLatenciaRechazaDuracionesNaN(t *testing.T) {
	w := &window{}
	w.add(5)
	w.add(math.NaN())

	st := w.stats()
	if math.IsNaN(st.P50MS) {
		t.Fatalf("p50 = %v: una muestra NaN envenena el percentil", st.P50MS)
	}
	if math.IsNaN(st.P95MS) {
		t.Fatalf("p95 = %v", st.P95MS)
	}
	if math.IsNaN(st.MeanMS) {
		t.Fatalf("mean = %v", st.MeanMS)
	}
}

// TestLatenciaRechazaDuracionesInfinitas falla cuando una duración infinita
// entra en la ventana: el máximo publicado queda en +Inf.
func TestLatenciaRechazaDuracionesInfinitas(t *testing.T) {
	w := &window{}
	w.add(5)
	w.add(math.Inf(1))

	st := w.stats()
	if math.IsInf(st.MaxMS, 1) {
		t.Fatalf("max_ms = %v: una muestra infinita envenena el máximo", st.MaxMS)
	}
	if math.IsInf(st.MeanMS, 1) {
		t.Fatalf("mean = %v", st.MeanMS)
	}
}

// TestLatenciaMaxMSNoEsElMaximoHistorico falla cuando max_ms y mean_ms se
// calculan sobre la ventana mientras count sigue siendo acumulado: el peor
// retardo observado en la ruta desaparece del snapshot.
func TestLatenciaMaxMSNoEsElMaximoHistorico(t *testing.T) {
	w := &window{}
	w.add(1000)
	for i := 1; i <= 300; i++ {
		w.add(float64(i))
	}

	st := w.stats()
	if st.MaxMS != 1000 {
		t.Fatalf("max_ms = %v pero el máximo histórico de la ruta fue 1000 ms (count acumulado = %d)", st.MaxMS, st.Count)
	}
}

// TestLatenciaCountYPercentilesDescribenDistintasPoblaciones documenta la
// inconsistencia: count acumula para siempre y los percentiles miran solo las
// últimas 256 muestras.
func TestLatenciaCountYPercentilesDescribenDistintasPoblaciones(t *testing.T) {
	w := &window{}
	for i := 1; i <= LatencyWindowSize+100; i++ {
		w.add(float64(i))
	}

	st := w.stats()
	if st.Count != LatencyWindowSize+100 {
		t.Fatalf("count = %d", st.Count)
	}
	// El p95 sale de las últimas 256 muestras (101..356), no de las 356: el
	// valor 356 es el máximo de la serie, no el percentil 95.
	if st.P95MS != 344 {
		t.Fatalf("p95 = %v: los percentiles tienen que salir de las últimas %d muestras", st.P95MS, LatencyWindowSize)
	}
}
