package obs

import "sync/atomic"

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
func SetQueueSource(src QueueSource) {
	if src == nil {
		return
	}
	queueSource.Store(&queueHolder{src: src})
}

// queueSnapshot lee la profundidad de cola de la fuente registrada.
func queueSnapshot() QueueStats {
	holder := queueSource.Load()
	if holder == nil || holder.src == nil {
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
