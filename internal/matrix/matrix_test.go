package matrix_test

import (
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

func TestVerdictStates(t *testing.T) {
	t.Parallel()

	states := []matrix.Verdict{
		matrix.VerdictPass,
		matrix.VerdictFail,
		matrix.VerdictNotEvaluated,
		matrix.VerdictEmitterOff,
		matrix.VerdictCaptureFailed,
	}

	if len(states) != 5 {
		t.Fatalf("got %d verdict states, want 5", len(states))
	}
}
