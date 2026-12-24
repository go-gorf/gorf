import { useEffect, useState, type FormEvent } from "react";
import { api, ApiError } from "./api";
import { label, show } from "./format";
import { go, href } from "./router";
import type { Field, Model, Row } from "./types";

interface Props {
  model: Model;
  id: string | null; // null for a new object
  say: (message: string) => void;
  onSessionEnded: () => void;
}

// What a form holds for a field while it is edited: text for everything
// but a checkbox, so that a half-typed number is not lost.
type Draft = Record<string, string | boolean>;

function draftOf(fields: Field[], row: Row): Draft {
  const draft: Draft = {};
  for (const field of fields) {
    const value = row[field.name];
    if (field.type === "boolean") draft[field.name] = Boolean(value);
    else if (field.type === "array" || field.type === "object")
      draft[field.name] = value === undefined || value === null ? "" : JSON.stringify(value, null, 2);
    else draft[field.name] = value === undefined || value === null ? "" : String(value);
  }
  return draft;
}

/** Reads a field back from the form as the API wants it. */
function valueOf(field: Field, draft: string | boolean): unknown {
  if (field.type === "boolean") return Boolean(draft);
  const text = String(draft);
  if (field.type === "integer" || field.type === "number") {
    if (text.trim() === "") return field.nullable ? null : 0;
    return Number(text);
  }
  if (field.type === "array" || field.type === "object") {
    return text.trim() === "" ? null : JSON.parse(text);
  }
  return text === "" && field.nullable ? null : text;
}

// The page that creates an object or edits one.
export function ModelForm({ model, id, say, onSessionEnded }: Props) {
  const editable = model.fields.filter((f) => !f.read_only);
  const fixed = model.fields.filter((f) => f.read_only);
  const [row, setRow] = useState<Row | null>(id === null ? {} : null);
  const [draft, setDraft] = useState<Draft>(() => draftOf(editable, {}));
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);

  useEffect(() => {
    if (id === null) return;
    let current = true;
    api
      .get(model.slug, id)
      .then((result) => {
        if (!current) return;
        setRow(result);
        setDraft(draftOf(model.fields.filter((f) => !f.read_only), result));
      })
      .catch((err) => {
        if (!current) return;
        if (err instanceof ApiError && err.status === 401) return onSessionEnded();
        setError(err instanceof ApiError && err.status === 404 ? `There is no ${model.name} ${id}.` : err.message);
      });
    return () => {
      current = false;
    };
  }, [model, id, onSessionEnded]);

  async function save(event: FormEvent) {
    event.preventDefault();
    setError("");
    const body: Row = {};
    const found: Record<string, string> = {};
    for (const field of editable) {
      try {
        body[field.name] = valueOf(field, draft[field.name]);
      } catch {
        found[field.name] = "is not valid JSON";
      }
    }
    setProblems(found);
    if (Object.keys(found).length > 0) return;

    setBusy(true);
    try {
      if (id === null) await api.create(model.slug, body);
      else await api.update(model.slug, id, body);
      say(id === null ? `${model.name} created.` : `${model.name} saved.`);
      go(model.slug);
    } catch (err) {
      setBusy(false);
      if (err instanceof ApiError && err.status === 401) return onSessionEnded();
      if (err instanceof ApiError) setProblems(err.fields);
      setError(err instanceof Error ? err.message : "Something went wrong.");
    }
  }

  async function remove() {
    if (id === null) return;
    setBusy(true);
    try {
      await api.remove(model.slug, id);
      say(`${model.name} deleted.`);
      go(model.slug);
    } catch (err) {
      setBusy(false);
      setConfirming(false);
      if (err instanceof ApiError && err.status === 401) return onSessionEnded();
      setError(err instanceof Error ? err.message : "Something went wrong.");
    }
  }

  const set = (name: string, value: string | boolean) => setDraft((d) => ({ ...d, [name]: value }));

  return (
    <>
      <header className="page-head">
        <div>
          <p className="crumbs">
            <a href={href(model.slug)}>{model.name}</a> <span aria-hidden="true">/</span>
          </p>
          <h1>{id === null ? `New ${model.name}` : `${model.name} ${id}`}</h1>
        </div>
      </header>

      {error && (
        <div className="notice" role="alert">
          {error}
        </div>
      )}

      {row === null && !error && <p className="muted">Loading…</p>}

      {row !== null && (
        <div className="form-layout">
          <form className="panel" onSubmit={save} noValidate>
            {editable.map((field) => (
              <FieldInput
                key={field.name}
                field={field}
                value={draft[field.name]}
                problem={problems[field.name]}
                onChange={(value) => set(field.name, value)}
              />
            ))}
            <div className="actions">
              <button className="primary" disabled={busy}>
                {busy ? "Saving…" : "Save"}
              </button>
              <a className="button" href={href(model.slug)}>
                Cancel
              </a>
              <span className="spacer" />
              {id !== null && (
                <button type="button" className="danger" disabled={busy} onClick={() => setConfirming(true)}>
                  Delete
                </button>
              )}
            </div>
          </form>

          {id !== null && fixed.length > 0 && (
            <aside className="panel details">
              <h2>Details</h2>
              <dl>
                {fixed.map((field) => (
                  <div key={field.name}>
                    <dt>{label(field.name)}</dt>
                    <dd>{show(row[field.name], field)}</dd>
                  </div>
                ))}
              </dl>
            </aside>
          )}
        </div>
      )}

      {confirming && (
        <div className="backdrop" onClick={() => setConfirming(false)}>
          <div className="dialog" role="alertdialog" aria-labelledby="confirm-title" onClick={(e) => e.stopPropagation()}>
            <h2 id="confirm-title">
              Delete {model.name} {id}?
            </h2>
            <p className="muted">This cannot be undone.</p>
            <div className="actions">
              <span className="spacer" />
              <button autoFocus onClick={() => setConfirming(false)}>
                Cancel
              </button>
              <button className="danger solid" disabled={busy} onClick={() => void remove()}>
                Delete
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}

interface InputProps {
  field: Field;
  value: string | boolean;
  problem?: string;
  onChange: (value: string | boolean) => void;
}

// One field of the form, drawn by its type.
function FieldInput({ field, value, problem, onChange }: InputProps) {
  const id = "field-" + field.name;
  const name = label(field.name);
  const described = problem ? id + "-problem" : undefined;

  if (field.type === "boolean") {
    return (
      <div className="field">
        <label className="switch" htmlFor={id}>
          <input id={id} type="checkbox" checked={Boolean(value)} onChange={(e) => onChange(e.target.checked)} />
          <span className="track" aria-hidden="true" />
          <span>{name}</span>
        </label>
        {problem && (
          <p className="problem" id={described}>
            {name} {problem}
          </p>
        )}
      </div>
    );
  }

  const text = String(value);
  const numeric = field.type === "integer" || field.type === "number";
  const structured = field.type === "array" || field.type === "object";
  const long = structured || text.length > 80 || text.includes("\n");
  return (
    <div className="field">
      <label htmlFor={id}>
        {name}
        {field.required && <span className="required"> required</span>}
      </label>
      {long ? (
        <textarea
          id={id}
          value={text}
          rows={structured ? 6 : 5}
          spellCheck={!structured}
          className={structured ? "code" : undefined}
          aria-invalid={Boolean(problem)}
          aria-describedby={described}
          onChange={(e) => onChange(e.target.value)}
        />
      ) : (
        <input
          id={id}
          type={numeric ? "number" : "text"}
          step={field.type === "integer" ? 1 : "any"}
          value={text}
          aria-invalid={Boolean(problem)}
          aria-describedby={described}
          onChange={(e) => onChange(e.target.value)}
        />
      )}
      {field.type === "datetime" && <p className="hint">A time such as 2026-01-31T09:00:00Z.</p>}
      {structured && <p className="hint">Written as JSON.</p>}
      {problem && (
        <p className="problem" id={described}>
          {name} {problem}
        </p>
      )}
    </div>
  );
}
