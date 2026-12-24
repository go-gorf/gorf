import { useState, type FormEvent } from "react";
import { call, resolve, type Document, type Operation, type Reply, type Schema } from "./api";

type Row = Record<string, unknown>;

interface Props {
  doc: Document;
  method: string;
  operation: Operation;
  /** The object as it is stored, for PUT and PATCH. */
  current: Row | null;
  onReply: (reply: Reply, sent: unknown) => void;
}

/** start is what a field's control holds for a stored value. */
function start(schema: Schema, value: unknown): string | boolean {
  if (schema.type === "boolean") return value === true;
  if (value == null) return "";
  if (schema.type === "array" || schema.type === "object" || schema.type === undefined) return JSON.stringify(value, null, 2);
  return String(value);
}

/** read turns what a control holds back into a value; undefined is "not given". */
function read(schema: Schema, held: string | boolean): unknown {
  if (typeof held === "boolean") return held;
  if (schema.type === "integer" || schema.type === "number") return held === "" ? undefined : Number(held);
  if (schema.type === "array" || schema.type === "object" || schema.type === undefined) {
    return held.trim() === "" ? undefined : JSON.parse(held);
  }
  return held === "" ? (schema.nullable ? null : undefined) : held;
}

// The form for one method that sends a body: a control for each field the
// model lets a client set, or the body written as JSON.
export function Writer({ doc, method, operation, current, onReply }: Props) {
  const schema = resolve(doc, operation.requestBody?.content?.["application/json"]?.schema);
  const properties = schema.properties ?? {};
  const required = schema.required ?? [];
  // What has to be given comes first; the document lists fields by name.
  const names = Object.keys(properties)
    .filter((name) => !resolve(doc, properties[name]).readOnly)
    .sort((a, b) => Number(required.includes(b)) - Number(required.includes(a)));
  const schemas = Object.fromEntries(names.map((name) => [name, resolve(doc, properties[name])]));

  const [held, setHeld] = useState<Record<string, string | boolean>>(() =>
    Object.fromEntries(names.map((name) => [name, start(schemas[name], current?.[name])])),
  );
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [raw, setRaw] = useState<string | null>(null);
  const [rawProblem, setRawProblem] = useState("");
  const [busy, setBusy] = useState(false);

  /** body reads the form: PATCH sends what differs, PUT everything, POST what was filled in. */
  const body = (): Row => {
    const out: Row = {};
    for (const name of names) {
      let value = read(schemas[name], held[name]);
      if (value === undefined && method === "PUT" && schemas[name].type === "string") value = "";
      if (value === undefined) continue;
      if (method === "PATCH" && current && JSON.stringify(current[name]) === JSON.stringify(value)) continue;
      out[name] = value;
    }
    return out;
  };

  const toggle = () => {
    if (raw !== null) return setRaw(null);
    try {
      setRaw(JSON.stringify(body(), null, 2));
    } catch {
      setRaw("{}");
    }
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setProblems({});
    setRawProblem("");
    let sent: unknown;
    try {
      sent = raw !== null ? JSON.parse(raw || "{}") : body();
    } catch {
      if (raw !== null) return setRawProblem("This is not valid JSON.");
      const structured = names.filter((name) => !["boolean", "integer", "number", "string"].includes(schemas[name].type ?? ""));
      return setProblems(Object.fromEntries(structured.map((name) => [name, "is not valid JSON"])));
    }
    setBusy(true);
    const reply = await call(method, location.pathname, sent);
    setBusy(false);
    const wrong = (reply.data as { fields?: Record<string, string> } | null)?.fields;
    if (wrong && typeof wrong === "object") setProblems(wrong);
    onReply(reply, sent);
  };

  return (
    <form onSubmit={submit}>
      {raw !== null ? (
        <div className="field">
          <textarea className="code" rows={8} aria-label="The body as JSON" value={raw} onChange={(e) => setRaw(e.target.value)} />
          {rawProblem && <p className="problem">{rawProblem}</p>}
        </div>
      ) : (
        <div className="browse-grid">
          {names.map((name) => {
            const field = schemas[name];
            const id = method + "-" + name;
            const value = held[name];
            const set = (next: string | boolean) => setHeld((all) => ({ ...all, [name]: next }));
            const problem = problems[name] && <p className="problem">{problems[name]}</p>;
            if (typeof value === "boolean") {
              return (
                <div className="field" key={name}>
                  <label className="browse-check" htmlFor={id}>
                    <input type="checkbox" id={id} checked={value} onChange={(e) => set(e.target.checked)} />
                    {name}
                  </label>
                  {problem}
                </div>
              );
            }
            const numeric = field.type === "integer" || field.type === "number";
            const plain = numeric || field.type === "string";
            const hint = !plain
              ? "JSON"
              : field.format === "date-time"
                ? "A time, as in the placeholder"
                : field.enum
                  ? "One of: " + field.enum.join(", ")
                  : "";
            return (
              <div className="field" key={name}>
                <label htmlFor={id}>
                  {name}
                  {required.includes(name) && method !== "PATCH" && <span className="required"> required</span>}
                </label>
                {!plain || field["x-gorf-text"] ? (
                  // A field the model marks as long text gets room.
                  <textarea id={id} rows={3} className={plain ? undefined : "code"} value={value} onChange={(e) => set(e.target.value)} />
                ) : (
                  <input
                    id={id}
                    type={numeric ? "number" : "text"}
                    step={field.type === "integer" ? 1 : "any"}
                    placeholder={field.format === "date-time" ? "2026-01-31T09:00:00Z" : undefined}
                    value={value}
                    onChange={(e) => set(e.target.value)}
                  />
                )}
                {hint && <p className="hint">{hint}</p>}
                {problem}
              </div>
            );
          })}
        </div>
      )}
      <div className="actions">
        <button className="primary" type="submit" disabled={busy}>
          {method}
        </button>
        <button type="button" onClick={toggle}>
          {raw !== null ? "Use the form" : "Write JSON"}
        </button>
      </div>
    </form>
  );
}
