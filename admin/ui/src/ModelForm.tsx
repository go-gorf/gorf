import { useEffect, useState, type FormEvent } from "react";
import { api, ApiError } from "./api";
import { idOf, label, show } from "./format";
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
// A field with choices that is a list holds the chosen ones.
type Value = string | boolean | string[];
type Draft = Record<string, Value>;

function draftOf(fields: Field[], row: Row, choices: Record<string, string[]> = {}): Draft {
  const draft: Draft = {};
  for (const field of fields) {
    const value = row[field.name];
    if (field.type === "boolean") draft[field.name] = Boolean(value);
    else if (field.type === "array" && choices[field.name])
      draft[field.name] = Array.isArray(value) ? value.map(String) : [];
    else if (field.type === "datetime") draft[field.name] = toPicker(value);
    else if (field.type === "array" || field.type === "object")
      draft[field.name] = value === undefined || value === null ? "" : JSON.stringify(value, null, 2);
    else draft[field.name] = value === undefined || value === null ? "" : String(value);
  }
  return draft;
}

/** A time as a date-and-time picker holds it: local, to the minute. */
function toPicker(value: unknown): string {
  const date = new Date(String(value));
  if (value === null || value === undefined || value === "" || isNaN(date.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

/** Reads a field back from the form as the API wants it. */
function valueOf(field: Field, draft: Value): unknown {
  if (Array.isArray(draft)) return draft;
  if (field.type === "boolean") return Boolean(draft);
  const text = String(draft);
  if (field.type === "integer" || field.type === "number") {
    if (text.trim() === "") return field.nullable ? null : 0;
    return Number(text);
  }
  if (field.type === "array" || field.type === "object") {
    return text.trim() === "" ? null : JSON.parse(text);
  }
  if (field.type === "datetime") {
    // The picker's time is local; the API wants the moment itself.
    return text === "" ? null : new Date(text).toISOString();
  }
  return text === "" && field.nullable ? null : text;
}

// The page that creates an object or edits one.
export function ModelForm({ model, id, say, onSessionEnded }: Props) {
  const editable = model.fields.filter((f) => !f.read_only);
  const fixed = model.fields.filter((f) => f.read_only);
  const [row, setRow] = useState<Row | null>(id === null ? {} : null);
  // What can be chosen is asked for again when the form opens: a group
  // made a moment ago has to be there to tick.
  const [choices, setChoices] = useState<Record<string, string[]>>(model.choices ?? {});
  useEffect(() => {
    if (!model.choices) return;
    let current = true;
    api
      .site()
      .then((site) => {
        const fresh = site.models.find((m) => m.slug === model.slug)?.choices;
        if (current && fresh) setChoices(fresh);
      })
      .catch(() => {
        // What the pages were opened with still serves.
      });
    return () => {
      current = false;
    };
  }, [model]);
  const mayChange = id === null ? model.can?.add !== false : model.can?.change !== false;
  const mayDelete = model.can?.delete !== false;
  const [draft, setDraft] = useState<Draft>(() => draftOf(editable, {}, choices));
  const [problems, setProblems] = useState<Record<string, string>>({});
  // What is typed into the fields that are never shown again.
  const secrets = model.secrets ?? [];
  const [typed, setTyped] = useState<Record<string, string>>({});
  useEffect(() => setTyped({}), [model, id]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const name = model.name.toLowerCase();

  useEffect(() => {
    if (id === null) return;
    let current = true;
    api
      .get(model.slug, id)
      .then((result) => {
        if (!current) return;
        setRow(result);
        setDraft(draftOf(model.fields.filter((f) => !f.read_only), result, model.choices ?? {}));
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

  // Where to go once saved, as Django's three buttons have it.
  type Then = "list" | "another" | "stay";

  async function save(then: Then) {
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
      const saved = id === null ? await api.create(model.slug, body) : await api.update(model.slug, id, body);
      // The secrets go after the object, which has to be there first.
      const savedId = id ?? idOf(model, saved);
      for (const secret of secrets) {
        const value = typed[secret.name] ?? "";
        if (value === "") continue;
        try {
          await api.secret(model.slug, savedId, secret.name, value);
        } catch (err) {
          if (err instanceof ApiError && err.status === 401) return onSessionEnded();
          const why = err instanceof ApiError ? (err.fields[secret.name] ?? err.message) : "something went wrong";
          setBusy(false);
          if (err instanceof ApiError) setProblems(err.fields);
          say(`The ${name} was ${id === null ? "added" : "changed"}, but its ${label(secret.name).toLowerCase()} was not set: it ${why}.`);
          if (id === null) return go(model.slug, savedId);
          setRow(saved);
          return;
        }
      }
      setTyped({});
      say(id === null ? `The ${name} was added.` : `The ${name} was changed.`);
      if (then === "list") return go(model.slug);
      setBusy(false);
      if (then === "another") {
        // Already on the page for a new one: empty it, since the address
        // does not change.
        if (id === null) setDraft(draftOf(editable, {}, choices));
        return go(model.slug, "new");
      }
      if (id === null) return go(model.slug, idOf(model, saved));
      setRow(saved);
      setDraft(draftOf(editable, saved, choices));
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
      say(`The ${name} was deleted.`);
      go(model.slug);
    } catch (err) {
      setBusy(false);
      setConfirming(false);
      if (err instanceof ApiError && err.status === 401) return onSessionEnded();
      setError(err instanceof Error ? err.message : "Something went wrong.");
    }
  }

  const set = (name: string, value: Value) => setDraft((d) => ({ ...d, [name]: value }));

  return (
    <>
      <header className="page-head">
        <h1>{id === null ? `Add ${name}` : mayChange ? `Change ${name}` : `View ${name}`}</h1>
      </header>

      {error && (
        <div className="notice" role="alert">
          {error}
        </div>
      )}

      {row === null && !error && (
        <div className="panel aligned" aria-busy="true">
          {[0, 1, 2, 3].map((n) => (
            <div key={n} className="field">
              <span className="bone short" />
              <span className="bone" />
            </div>
          ))}
          <span className="sr">Loading…</span>
        </div>
      )}

      {row !== null && (
        <div className="form-layout">
          <form
            className="panel aligned"
            noValidate
            onSubmit={(event: FormEvent) => {
              event.preventDefault();
              if (mayChange) void save("list");
            }}
          >
            {editable.map((field) => (
              <FieldInput
                key={field.name}
                field={field}
                value={draft[field.name]}
                problem={problems[field.name]}
                choices={choices[field.name]}
                disabled={!mayChange}
                onChange={(value) => set(field.name, value)}
              />
            ))}
            {mayChange &&
              secrets.map((secret) => {
                const fieldId = "secret-" + secret.name;
                const problem = problems[secret.name];
                return (
                  <div key={secret.name} className="field">
                    <label htmlFor={fieldId}>{label(secret.name)}</label>
                    <input
                      id={fieldId}
                      type="password"
                      autoComplete="new-password"
                      value={typed[secret.name] ?? ""}
                      placeholder={id === null ? "" : "Leave empty to keep the current one"}
                      aria-invalid={problem ? true : undefined}
                      onChange={(e) => setTyped((t) => ({ ...t, [secret.name]: e.target.value }))}
                    />
                    {problem && <p className="problem">{problem}</p>}
                    {secret.help && <p className="hint">{secret.help}</p>}
                  </div>
                );
              })}
            <div className="submit-row">
              {id !== null && mayDelete && (
                <button type="button" className="danger" disabled={busy} onClick={() => setConfirming(true)}>
                  Delete
                </button>
              )}
              <span className="spacer" />
              {!mayChange && (
                <a className="button" href={href(model.slug)}>
                  Close
                </a>
              )}
              {mayChange && model.can?.add !== false && (
                <button type="button" disabled={busy} onClick={() => void save("another")}>
                  Save and add another
                </button>
              )}
              {mayChange && (
                <button type="button" disabled={busy} onClick={() => void save("stay")}>
                  Save and continue editing
                </button>
              )}
              {mayChange && (
                <button className="primary" disabled={busy}>
                  {busy ? "Saving…" : "Save"}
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
            <h2 id="confirm-title">Are you sure?</h2>
            <p className="muted">
              The {name} {id} will be deleted. This cannot be undone.
            </p>
            <div className="actions">
              <span className="spacer" />
              <button autoFocus onClick={() => setConfirming(false)}>
                No, take me back
              </button>
              <button className="danger solid" disabled={busy} onClick={() => void remove()}>
                Yes, I'm sure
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
  value: Value;
  problem?: string;
  choices?: string[];
  disabled?: boolean;
  onChange: (value: Value) => void;
}

// One field of the form, drawn by its type.
function FieldInput({ field, value, problem, choices, disabled, onChange }: InputProps) {
  const id = "field-" + field.name;
  const name = label(field.name);
  const described = problem ? id + "-problem" : undefined;

  // A list with a fixed set of values: boxes to tick.
  if (Array.isArray(value)) {
    const offered = [...new Set([...(choices ?? []), ...value])];
    const toggle = (choice: string, on: boolean) =>
      onChange(on ? [...value, choice] : value.filter((v) => v !== choice));
    return (
      <fieldset className="field choices" disabled={disabled}>
        <legend>
          {name} <span className="required">{value.length} chosen</span>
        </legend>
        {offered.length === 0 && <p className="hint">There are none to choose from yet.</p>}
        <div className="choice-grid">
          {offered.map((choice) => (
            <label key={choice} className="choice">
              <input type="checkbox" checked={value.includes(choice)} onChange={(e) => toggle(choice, e.target.checked)} />
              <span>{choice}</span>
            </label>
          ))}
        </div>
        {problem && (
          <p className="problem" id={described}>
            {name} {problem}
          </p>
        )}
      </fieldset>
    );
  }

  // One value out of a fixed set: a menu.
  if (choices && field.type === "string") {
    return (
      <div className="field">
        <label htmlFor={id}>{name}</label>
        <select id={id} value={String(value)} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
          {!field.required && <option value="">—</option>}
          {[...new Set([...choices, ...(value ? [String(value)] : [])])].map((choice) => (
            <option key={choice}>{choice}</option>
          ))}
        </select>
        {problem && (
          <p className="problem" id={described}>
            {name} {problem}
          </p>
        )}
      </div>
    );
  }

  if (field.type === "boolean") {
    return (
      <div className="field">
        <label htmlFor={id}>{name}</label>
        <label className="switch">
          <input id={id} type="checkbox" checked={Boolean(value)} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
          <span className="track" aria-hidden="true" />
          <span className="state">{value ? "Yes" : "No"}</span>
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
  const long = structured || field.text === true || text.length > 80 || text.includes("\n");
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
          disabled={disabled}
          className={structured ? "code" : undefined}
          aria-invalid={Boolean(problem)}
          aria-describedby={described}
          onChange={(e) => onChange(e.target.value)}
        />
      ) : (
        <input
          id={id}
          type={numeric ? "number" : field.type === "datetime" ? "datetime-local" : "text"}
          step={field.type === "integer" ? 1 : "any"}
          disabled={disabled}
          value={text}
          aria-invalid={Boolean(problem)}
          aria-describedby={described}
          onChange={(e) => onChange(e.target.value)}
        />
      )}
      {field.type === "datetime" && !disabled && (
        <p className="hint">
          In your own time zone.{" "}
          <button type="button" className="link" onClick={() => onChange(toPicker(new Date().toISOString()))}>
            Now
          </button>
          {text !== "" && (
            <>
              {" · "}
              <button type="button" className="link" onClick={() => onChange("")}>
                Clear
              </button>
            </>
          )}
        </p>
      )}
      {structured && <p className="hint">Written as JSON.</p>}
      {problem && (
        <p className="problem" id={described}>
          {name} {problem}
        </p>
      )}
    </div>
  );
}
