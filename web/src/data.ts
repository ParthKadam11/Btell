import type { MatrixRow } from "./types";

export async function loadRows(): Promise<MatrixRow[]> {
  const base = import.meta.env.BASE_URL;
  const response = await fetch(`${base}results.json`);
  if (!response.ok) {
    throw new Error(`Could not load results.json (${response.status})`);
  }
  return response.json();
}
