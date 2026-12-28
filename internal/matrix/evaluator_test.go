package matrix_test

import (
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

func TestEvaluateEmptyCapture(t *testing.T) {
	t.Parallel()

	got := matrix.Evaluate(matrix.Capture{CaptureAttempted: false, EmitterConfigured: false, SpanCount: 0, CanaryPresent: false, NotEvaluated: false}, false)
	if got != matrix.VerdictCaptureFailed {
		t.Fatalf("verdict = %q, want %q", got, matrix.VerdictCaptureFailed)
	}
}

func TestEvaluateEmitterOff(t *testing.T) {
	t.Parallel()

	capture := matrix.Capture{CaptureAttempted: true, EmitterConfigured: false, SpanCount: 0, CanaryPresent: false, NotEvaluated: false}
	got := matrix.Evaluate(capture, true)
	if got != matrix.VerdictEmitterOff {
		t.Fatalf("verdict = %q, want %q", got, matrix.VerdictEmitterOff)
	}
}

func TestEvaluatePassAndFail(t *testing.T) {
	t.Parallel()

	capture := matrix.Capture{CaptureAttempted: true, EmitterConfigured: true, SpanCount: 1, CanaryPresent: true, NotEvaluated: false}
	if got := matrix.Evaluate(capture, true); got != matrix.VerdictPass {
		t.Fatalf("passing verdict = %q, want %q", got, matrix.VerdictPass)
	}
	if got := matrix.Evaluate(capture, false); got != matrix.VerdictFail {
		t.Fatalf("failing verdict = %q, want %q", got, matrix.VerdictFail)
	}
}

func TestEvaluateNotEvaluated(t *testing.T) {
	t.Parallel()

	capture := matrix.Capture{CaptureAttempted: true, EmitterConfigured: true, SpanCount: 1, CanaryPresent: true, NotEvaluated: true}
	got := matrix.Evaluate(capture, true)
	if got != matrix.VerdictNotEvaluated {
		t.Fatalf("verdict = %q, want %q", got, matrix.VerdictNotEvaluated)
	}
}
