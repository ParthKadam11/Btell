import type { MatrixRow } from "./types";
import type { Reference } from "./reference";

async function loadJSON(name: string): Promise<unknown> {
  const response = await fetch(`${import.meta.env.BASE_URL}${name}`);
  if (!response.ok) {
    throw new Error(`Could not load ${name} (${response.status})`);
  }
  return response.json();
}

export type MatrixFile = {
  checks_version: string;
  rows: MatrixRow[];
};

export async function loadRows(): Promise<MatrixRow[]> {
  return (await loadMatrix()).rows;
}

export async function loadMatrix(): Promise<MatrixFile> {
  const value = await loadJSON("results.json");
  if (Array.isArray(value)) {
    return { checks_version: "", rows: value as MatrixRow[] };
  }
  if (value && typeof value === "object" && Array.isArray((value as { results?: unknown }).results)) {
    const file = value as { checks_version?: string; results: MatrixRow[] };
    return { checks_version: file.checks_version ?? "", rows: file.results };
  }
  throw new Error("The results file has an unexpected format.");
}

export async function loadReference(): Promise<Reference> {
  const value = await loadJSON("reference.json") as Reference;
  if (!value || typeof value.current !== "object" || !Array.isArray(value.history)) {
    throw new Error("The evidence details have an unexpected format.");
  }
  return value;
}
