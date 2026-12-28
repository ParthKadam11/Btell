import { useEffect, useState } from "react";
import { CircleAlert, CircleCheck, CircleDashed, CircleX, TriangleAlert } from "lucide-react";
import type { MatrixRow, Verdict } from "./types";

export const verdictLabels: Record<Verdict, string> = {
  PASS: "Passed",
  FAIL: "Gap found",
  "NOT-EVALUATED": "Pending",
  "EMITTER-OFF": "Telemetry disabled",
  "capture-failed": "Capture failed",
};

export const allVerdicts: Verdict[] = ["PASS", "FAIL", "NOT-EVALUATED", "EMITTER-OFF", "capture-failed"];

export function rowKey(row: MatrixRow) {
  return `${row.agent}/${row.check}`;
}

export function verdictClass(verdict: Verdict) {
  if (verdict === "PASS") return "pass";
  if (verdict === "FAIL") return "fail";
  return "pending";
}

export function VerdictBadge({ verdict }: { verdict: Verdict }) {
  const Icon = verdict === "PASS" ? CircleCheck
    : verdict === "FAIL" ? CircleX
    : verdict === "capture-failed" ? TriangleAlert
    : verdict === "EMITTER-OFF" ? CircleAlert
    : CircleDashed;
  return (
    <span className={`verdict verdict-${verdictClass(verdict)}`}>
      <Icon size={15} aria-hidden="true" />
      {verdictLabels[verdict]}
    </span>
  );
}

export const categories = [
  {
    title: "Permissions and policies",
    checks: ["approval-gated-no-decision", "denial-reason-mislabelled", "denied-action-not-recorded", "denied-as-executed"],
  },
  {
    title: "Tools and commands",
    checks: ["resolved-command-not-template", "tool-success-did-nothing"],
  },
  {
    title: "Usage and cost",
    checks: ["cached-tokens-miscounted", "cost-attribute-missing", "token-usage-double-counted"],
  },
  {
    title: "Sessions and reliability",
    checks: ["conversation-boundary-missing", "emitter-off-empty", "invisible-retries", "sub-agent-unlinked"],
  },
];

export function groupChecks(checks: string[]) {
  const known = new Set(categories.flatMap((category) => category.checks));
  const groups = categories.map((category) => ({
    title: category.title,
    checks: category.checks.filter((check) => checks.includes(check)),
  }));
  groups.push({ title: "Other checks", checks: checks.filter((check) => !known.has(check)) });
  return groups.filter((group) => group.checks.length > 0);
}

export function useMediaQuery(query: string) {
  const [matches, setMatches] = useState(() => window.matchMedia(query).matches);
  useEffect(() => {
    const media = window.matchMedia(query);
    const update = () => setMatches(media.matches);
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, [query]);
  return matches;
}

export type Theme = "system" | "light" | "dark";

export function useTheme() {
  const [theme, setTheme] = useState<Theme>(() => {
    try {
      const saved = localStorage.getItem("btell-theme");
      return saved === "light" || saved === "dark" ? saved : "system";
    } catch {
      return "system";
    }
  });
  const systemDark = useMediaQuery("(prefers-color-scheme: dark)");
  const resolved = theme === "system" ? (systemDark ? "dark" : "light") : theme;

  useEffect(() => {
    document.documentElement.dataset.theme = resolved;
    document.querySelector('meta[name="theme-color"]')?.setAttribute(
      "content",
      resolved === "dark" ? "#172321" : "#f1ecdf",
    );
    try {
      if (theme === "system") localStorage.removeItem("btell-theme");
      else localStorage.setItem("btell-theme", theme);
    } catch {
      // The selected theme still applies when browser storage is unavailable.
    }
  }, [theme, resolved]);

  return { theme, setTheme, resolved };
}
