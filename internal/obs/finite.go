package obs

import (
	"math"
)

// isFinite dice si el valor es un número real finito.
func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// finiteOrZero deja en cero el valor que no se puede serializar en JSON.
func finiteOrZero(v float64) float64 {
	if !isFinite(v) {
		return 0
	}
	return v
}
