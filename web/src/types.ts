export type Verdict = "PASS" | "FAIL" | "NOT-EVALUATED" | "EMITTER-OFF" | "capture-failed";

export type MatrixRow = {
  agent: string;
  agent_version?: string;
  check: string;
  verdict: Verdict;
  capture?: string;
  reason?: string;
  reproduce?: string;
};
