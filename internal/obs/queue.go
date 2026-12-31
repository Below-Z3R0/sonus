package obs

import (
	"reflect"
	"sync/atomic"
)

// QueueStats describe la profundidad actual de la cola de jobs.
type QueueStats struct {
	Depth    int `json:"depth"`
	Queued   int `json:"queued"`
	Running  int `json:"running"`
	Capacity int `json:"capacity"`
}

// QueueSource entrega la profundidad de la cola de jobs al snapshot.
type QueueSource interface {
	QueuedJobs() int
	RunningJobs() int
	JobCapacity() int
}

// queueHolder evita que atomic.Value rechace tipos distintos.
type queueHolder struct {
	src QueueSource
}

var queueSource atomic.Pointer[queueHolder]

// SetQueueSource registra la fuente de la que se lee la profundidad de cola.
// SetQueueSource(nil) desregistra la fuente anterior.
func SetQueueSource(src QueueSource) {
	if src == nil {
		queueSource.Store(nil)
		return
	}
	queueSource.Store(&queueHolder{src: src})
}

// queueSnapshot lee la profundidad de cola de la fuente registrada.
func queueSnapshot() QueueStats {
	holder := queueSource.Load()
	if holder == nil || isNilQueueSource(holder.src) {
		return QueueStats{}
	}
	queued := holder.src.QueuedJobs()
	running := holder.src.RunningJobs()
	return QueueStats{
		Depth:    queued + running,
		Queued:   queued,
		Running:  running,
		Capacity: holder.src.JobCapacity(),
	}
}

// isNilQueueSource detecta una fuente con nil tipado: un puntero nil guardado
// en la interfaz no es nil para ==, pero revienta al invocar un método con
// receptor nil.
func isNilQueueSource(src QueueSource) bool {
	if src == nil {
		return true
	}
	v := reflect.ValueOf(src)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return v.IsNil()
	default:
		return false
	}
}
