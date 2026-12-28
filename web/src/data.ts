import type { MatrixRow } from "./types";
import type { Reference } from "./reference";

async function loadJSON(name: string): Promise<unknown> {
  const response = await fetch(`${import.meta.env.BASE_URL}${name}`);
  if (!response.ok) {
    throw new Error(`Could not load ${name} (${response.status})`);
  }
  return response.json();
}

export async function loadRows(): Promise<MatrixRow[]> {
  return await loadJSON("results.json") as MatrixRow[];
}

export async function loadReference(): Promise<Reference> {
  const value = await loadJSON("reference.json") as Reference;
  if (!value || typeof value.current !== "object" || !Array.isArray(value.history)) {
    throw new Error("The evidence details have an unexpected format.");
  }
  return value;
}
