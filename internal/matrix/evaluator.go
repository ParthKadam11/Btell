package matrix

// Capture is the observed state needed before a gap check can become PASS or FAIL.
type Capture struct {
	CaptureAttempted  bool
	EmitterConfigured bool
	SpanCount         int
	CanaryPresent     bool
	NotEvaluated      bool
}

// Evaluate assigns the only honest verdict permitted by the capture state.
func Evaluate(capture Capture, checkPassed bool) Verdict {
	if capture.NotEvaluated {
		return VerdictNotEvaluated
	}
	if capture.CaptureAttempted && !capture.EmitterConfigured {
		return VerdictEmitterOff
	}
	if capture.SpanCount <= 0 || !capture.CanaryPresent {
		return VerdictCaptureFailed
	}
	if checkPassed {
		return VerdictPass
	}
	return VerdictFail
}
