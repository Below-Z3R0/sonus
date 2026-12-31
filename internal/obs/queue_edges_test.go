package obs

import "testing"

// edgeQueue es un doble de la fuente de cola para los tests de bordes.
type edgeQueue struct {
	queued   int
	running  int
	capacity int
}

func (q edgeQueue) QueuedJobs() int  { return q.queued }
func (q edgeQueue) RunningJobs() int { return q.running }
func (q edgeQueue) JobCapacity() int { return q.capacity }

// edgeQueuePtr es una fuente de cola con receptor puntero: sirve para probar
// el nil tipado.
type edgeQueuePtr struct {
	queued int
}

func (q *edgeQueuePtr) QueuedJobs() int  { return q.queued }
func (q *edgeQueuePtr) RunningJobs() int { return 0 }
func (q *edgeQueuePtr) JobCapacity() int { return 0 }

// TestColaSinFuenteDevuelveTodoACero cubre la cola vacía: sin fuente
// registrada el snapshot tiene que devolver los cuatro campos en cero.
func TestColaSinFuenteDevuelveTodoACero(t *testing.T) {
	resetEdge(t)

	jobs := Current().Jobs
	if jobs.Depth != 0 || jobs.Queued != 0 || jobs.Running != 0 || jobs.Capacity != 0 {
		t.Fatalf("jobs = %#v", jobs)
	}
}

// TestSetQueueSourceNilDesregistraLaFuente falla cuando SetQueueSource(nil)
// es un no-op silencioso: la fuente anterior sigue viva y no hay forma
// pública de desregistrarla.
func TestSetQueueSourceNilDesregistraLaFuente(t *testing.T) {
	resetEdge(t)
	SetQueueSource(edgeQueue{queued: 2, running: 1, capacity: 50})

	SetQueueSource(nil)

	jobs := Current().Jobs
	if jobs.Depth != 0 {
		t.Fatalf("depth = %d: SetQueueSource(nil) no desregistró la fuente anterior (queued=%d running=%d)", jobs.Depth, jobs.Queued, jobs.Running)
	}
}

// TestColaConNilTipadoNoRevienta falla cuando una interfaz con nil tipado
// pasa el chequeo src == nil y el snapshot entra en panic al leerla.
func TestColaConNilTipadoNoRevienta(t *testing.T) {
	resetEdge(t)
	var src *edgeQueuePtr
	SetQueueSource(src)

	panicked := func() (p bool) {
		defer func() {
			if r := recover(); r != nil {
				p = true
			}
		}()
		Current()
		return false
	}()
	if panicked {
		t.Fatal("Current() entró en panic con una fuente de cola con nil tipado")
	}
}

// TestColaConFuenteValidaSumaQueuedYRunning comprueba la aritmética de la
// profundidad: en cola más en ejecución.
func TestColaConFuenteValidaSumaQueuedYRunning(t *testing.T) {
	resetEdge(t)
	SetQueueSource(edgeQueue{queued: 4, running: 3, capacity: 10})

	jobs := Current().Jobs
	if jobs.Depth != 7 {
		t.Fatalf("depth = %d", jobs.Depth)
	}
	if jobs.Queued != 4 || jobs.Running != 3 || jobs.Capacity != 10 {
		t.Fatalf("jobs = %#v", jobs)
	}
}

// TestSetQueueSourceReemplazaLaFuenteAnterior comprueba que registrar una
// fuente nueva deja de leer la vieja.
func TestSetQueueSourceReemplazaLaFuenteAnterior(t *testing.T) {
	resetEdge(t)
	SetQueueSource(edgeQueue{queued: 9, running: 9, capacity: 9})
	SetQueueSource(edgeQueue{queued: 1, running: 0, capacity: 5})

	jobs := Current().Jobs
	if jobs.Depth != 1 {
		t.Fatalf("depth = %d, se esperaba la fuente nueva", jobs.Depth)
	}
	if jobs.Capacity != 5 {
		t.Fatalf("capacity = %d", jobs.Capacity)
	}
}
