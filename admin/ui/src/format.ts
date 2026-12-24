import type { Field, Model, Row } from "./types";

/** "created_at" reads as "Created at". */
export function label(name: string): string {
  const words = name.replace(/_/g, " ").trim();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** A value as a table cell shows it. */
export function show(value: unknown, field?: Field): string {
  if (value === null || value === undefined || value === "") return "—";
  if (field?.type === "datetime") {
    const date = new Date(String(value));
    return isNaN(date.getTime())
      ? String(value)
      : date.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
  }
  if (typeof value === "object") return JSON.stringify(value);
  return String(value);
}

/** An object's id: the field called id, or else its first read-only one. */
export function idOf(model: Model, row: Row): string {
  if ("id" in row) return String(row.id);
  const key = model.fields.find((f) => f.read_only) ?? model.fields[0];
  return String(row[key.name]);
}

export function plural(count: number, word: string): string {
  return `${count.toLocaleString()} ${word}${count === 1 ? "" : "s"}`;
}
