import { useEffect, useState, type FormEvent } from "react";
import { api, ApiError } from "./api";
import { idOf, label, plural, show } from "./format";
import { go, href, navigate } from "./router";
import type { Field, Model, Page, Row } from "./types";

interface Props {
  model: Model;
  query: URLSearchParams;
  say: (message: string) => void;
  onSessionEnded: () => void;
}

// A model's objects as a table that can be searched, sorted and paged.
// What is shown is all in the address, so a list can be linked to.
/** cursorOf reads the cursor out of a page's link to the next one. */
function cursorOf(next: string | null): string | null {
  return next ? new URL(next, location.href).searchParams.get("cursor") : null;
}

export function ModelList({ model, query, say, onSessionEnded }: Props) {
  const [chosen, setChosen] = useState<string[]>([]);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [reloads, setReloads] = useState(0);
  const [page, setPage] = useState<Page | null>(null);
  const [error, setError] = useState("");
  const [search, setSearch] = useState(query.get("search") ?? "");
  const key = query.toString();

  useEffect(() => {
    let current = true;
    setError("");
    setChosen([]);
    api
      .list(model.slug, new URLSearchParams(key))
      .then((result) => current && setPage(result))
      .catch((err) => {
        if (!current) return;
        if (err instanceof ApiError && err.status === 401) return onSessionEnded();
        setError(err instanceof Error ? err.message : "Something went wrong.");
      });
    return () => {
      current = false;
    };
  }, [model.slug, key, reloads, onSessionEnded]);

  // Deletes the chosen rows one by one, and says how it went.
  async function removeChosen() {
    setBusy(true);
    const results = await Promise.allSettled(chosen.map((id) => api.remove(model.slug, id)));
    setBusy(false);
    setConfirming(false);
    const refused = results.filter((r) => r.status === "rejected");
    if (refused.some((r) => r.reason instanceof ApiError && r.reason.status === 401)) return onSessionEnded();
    const done = results.length - refused.length;
    if (refused.length > 0) setError(`${refused.length} of ${results.length} could not be deleted.`);
    if (done > 0) say(`Deleted ${plural(done, name)}.`);
    setReloads((n) => n + 1);
  }

  const change = (values: Record<string, string | null>) => {
    const next = new URLSearchParams(key);
    // A cursor belongs to the list as it was searched and filtered.
    if (!("cursor" in values)) next.delete("cursor");
    for (const [name, value] of Object.entries(values)) {
      if (value === null || value === "") next.delete(name);
      else next.set(name, value);
    }
    go(model.slug, undefined, next);
  };

  const submitSearch = (event: FormEvent) => {
    event.preventDefault();
    change({ search: search.trim(), page: null });
  };

  const columns = model.list
    .map((name) => model.fields.find((f) => f.name === name))
    .filter((f): f is Field => f !== undefined);
  const name = model.name.toLowerCase();
  const mayAdd = model.can?.add !== false;
  const mayChange = model.can?.change !== false;
  const mayDelete = model.can?.delete !== false;
  const ids = page?.results.map((row) => idOf(model, row)) ?? [];
  const all = ids.length > 0 && chosen.length === ids.length;
  const width = columns.length + (mayDelete ? 1 : 0);
  const filters = model.filters ?? [];
  const activeFilters = filters.filter((f) => query.has(f)).length;
  const withoutFilters = () => {
    const next = new URLSearchParams(key);
    for (const f of filters) next.delete(f);
    next.delete("page");
    next.delete("cursor");
    return next;
  };
  const ordering = query.get("ordering") ?? "";
  const number = Number(query.get("page") ?? 1);
  const size = page && page.results.length > 0 && page.next ? page.results.length : null;
  const first = page && size ? (number - 1) * size + 1 : null;

  return (
    <>
      <header className="page-head">
        <div>
          <h1>
            Select {name} to {mayChange ? "change" : "view"}
          </h1>
          <p className="muted subtitle">{page && page.count !== undefined ? plural(page.count, name) : "\u00a0"}</p>
        </div>
        {mayAdd && (
          <a className="button primary" href={href(model.slug, "new")}>
            <span aria-hidden="true">+</span> Add {name}
          </a>
        )}
      </header>

      {error && (
        <div className="notice" role="alert">
          {error}
        </div>
      )}

      {(model.search || filters.length > 0) && (
        <div className="toolbar">
          {model.search && (
            <form className="search" onSubmit={submitSearch} role="search">
              <input
                type="search"
                placeholder={`Search ${name}s`}
                aria-label={`Search ${name}s`}
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
              <button>Search</button>
            </form>
          )}
          {filters.map((field) => {
            const now = query.get(field);
            return (
              <div key={field} className="segmented" role="group" aria-label={`Filter by ${label(field).toLowerCase()}`}>
                <span className="segmented-label">{label(field)}</span>
                {[
                  { value: null, text: "All" },
                  { value: "true", text: "Yes" },
                  { value: "false", text: "No" },
                ].map((option) => (
                  <button
                    key={option.text}
                    type="button"
                    aria-pressed={now === option.value}
                    onClick={() => change({ [field]: option.value, page: null })}
                  >
                    {option.text}
                  </button>
                ))}
              </div>
            );
          })}
          {(query.get("search") || activeFilters > 0) && (
            <button
              type="button"
              className="quiet"
              onClick={() => {
                setSearch("");
                const next = withoutFilters();
                next.delete("search");
                go(model.slug, undefined, next);
              }}
            >
              Clear
            </button>
          )}
        </div>
      )}

      {chosen.length > 0 && (
        <div className="selection-bar" role="status">
          <strong>
            {chosen.length} of {ids.length} selected
          </strong>
          <span className="spacer" />
          <button type="button" className="quiet" onClick={() => setChosen([])}>
            Clear selection
          </button>
          <button type="button" className="danger" onClick={() => setConfirming(true)}>
            Delete selected
          </button>
        </div>
      )}

      <div className="table-wrap">
        <table className="results">
          <thead>
            <tr>
              {mayDelete && (
                <th className="tick">
                  <input
                    type="checkbox"
                    aria-label="Select all on this page"
                    checked={all}
                    onChange={(e) => setChosen(e.target.checked ? ids : [])}
                  />
                </th>
              )}
              {columns.map((field) => {
                const sortable = model.sortable.includes(field.name);
                const direction = ordering === field.name ? "ascending" : ordering === "-" + field.name ? "descending" : undefined;
                return (
                  <th key={field.name} aria-sort={direction}>
                    {sortable ? (
                      <button
                        className="sort"
                        onClick={() =>
                          change({ ordering: ordering === field.name ? "-" + field.name : field.name, page: null })
                        }
                      >
                        {label(field.name)}
                        <span className="arrow">{direction === "ascending" ? "↑" : direction === "descending" ? "↓" : ""}</span>
                      </button>
                    ) : (
                      label(field.name)
                    )}
                  </th>
                );
              })}
            </tr>
          </thead>
          <tbody>
            {page?.results.map((row) => (
              <ListRow
                key={idOf(model, row)}
                model={model}
                columns={columns}
                row={row}
                chosen={mayDelete ? chosen.includes(idOf(model, row)) : undefined}
                onChoose={(on) =>
                  setChosen((c) => (on ? [...c, idOf(model, row)] : c.filter((id) => id !== idOf(model, row))))
                }
              />
            ))}
            {page && page.results.length === 0 && (
              <tr className="none">
                <td colSpan={width}>
                  {query.get("search") || activeFilters > 0 ? `No ${name}s match.` : `There are no ${name}s yet.`}
                </td>
              </tr>
            )}
            {!page &&
              !error &&
              [0, 1, 2].map((n) => (
                <tr key={n} className="none loading" aria-hidden={n > 0}>
                  <td colSpan={width}>
                    <span className="bone" />
                    {n === 0 && <span className="sr">Loading…</span>}
                  </td>
                </tr>
              ))}
          </tbody>
        </table>
      </div>

      {page && page.count !== undefined && (page.previous || page.next) && (
        <footer className="pager">
          <span className="muted">
            {first !== null ? `${first}–${first + page.results.length - 1} of ${page.count.toLocaleString()}` : `Page ${number}`}
          </span>
          <button disabled={!page.previous} onClick={() => change({ page: String(number - 1) })}>
            ← Previous
          </button>
          <button disabled={!page.next} onClick={() => change({ page: String(number + 1) })}>
            Next →
          </button>
        </footer>
      )}

      {/* A store that pages by cursor only knows the way forward. */}
      {page && page.count === undefined && (page.next || query.has("cursor")) && (
        <footer className="pager">
          <span className="muted">{query.has("cursor") ? "Further on" : "From the start"}</span>
          <button disabled={!query.has("cursor")} onClick={() => change({ cursor: null })}>
            ← First
          </button>
          <button disabled={!page.next} onClick={() => change({ cursor: cursorOf(page.next) })}>
            Next →
          </button>
        </footer>
      )}

      {confirming && (
        <div className="backdrop" onClick={() => setConfirming(false)}>
          <div className="dialog" role="alertdialog" aria-labelledby="confirm-title" onClick={(e) => e.stopPropagation()}>
            <h2 id="confirm-title">Are you sure?</h2>
            <p className="muted">
              {plural(chosen.length, name)} will be deleted. This cannot be undone.
            </p>
            <div className="actions">
              <span className="spacer" />
              <button autoFocus onClick={() => setConfirming(false)}>
                No, take me back
              </button>
              <button className="danger solid" disabled={busy} onClick={() => void removeChosen()}>
                Yes, I'm sure
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}

interface RowProps {
  model: Model;
  columns: Field[];
  row: Row;
  chosen?: boolean; // undefined when rows cannot be chosen
  onChoose: (on: boolean) => void;
}

function ListRow({ model, columns, row, chosen, onChoose }: RowProps) {
  const target = href(model.slug, idOf(model, row));
  return (
    <tr onClick={() => navigate(target)} className={chosen ? "chosen" : undefined}>
      {chosen !== undefined && (
        <td className="tick" onClick={(e) => e.stopPropagation()}>
          <input
            type="checkbox"
            aria-label={`Select ${idOf(model, row)}`}
            checked={chosen}
            onChange={(e) => onChoose(e.target.checked)}
          />
        </td>
      )}
      {columns.map((field, index) => {
        const value = row[field.name];
        const cell =
          field.type === "boolean" ? (
            <span className={value ? "badge yes" : "badge no"}>{value ? "Yes" : "No"}</span>
          ) : (
            show(value, field)
          );
        // The first cell is a link, so that a row can be opened by keyboard.
        return <td key={field.name}>{index === 0 ? <a href={target}>{cell}</a> : cell}</td>;
      })}
    </tr>
  );
}
