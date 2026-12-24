import { useEffect, useState, type FormEvent } from "react";
import { api, ApiError } from "./api";
import { idOf, label, plural, show } from "./format";
import { go, href } from "./router";
import type { Field, Model, Page, Row } from "./types";

interface Props {
  model: Model;
  query: URLSearchParams;
  onSessionEnded: () => void;
}

// A model's objects as a table that can be searched, sorted and paged.
// What is shown is all in the address, so a list can be linked to.
export function ModelList({ model, query, onSessionEnded }: Props) {
  const [page, setPage] = useState<Page | null>(null);
  const [error, setError] = useState("");
  const [search, setSearch] = useState(query.get("search") ?? "");
  const key = query.toString();

  useEffect(() => {
    let current = true;
    setError("");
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
  }, [model.slug, key, onSessionEnded]);

  const change = (values: Record<string, string | null>) => {
    const next = new URLSearchParams(key);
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
  const ordering = query.get("ordering") ?? "";
  const number = Number(query.get("page") ?? 1);
  const size = page && page.results.length > 0 && page.next ? page.results.length : null;
  const first = page && size ? (number - 1) * size + 1 : null;

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{model.name}</h1>
          <p className="muted">{page ? plural(page.count, "object") : " "}</p>
        </div>
        {model.can?.add !== false && (
          <a className="button primary" href={href(model.slug, "new")}>
            New {model.name}
          </a>
        )}
      </header>

      {model.search && (
        <form className="toolbar" onSubmit={submitSearch} role="search">
          <input
            type="search"
            placeholder={`Search ${model.name}`}
            aria-label={`Search ${model.name}`}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <button>Search</button>
          {query.get("search") && (
            <button
              type="button"
              className="quiet"
              onClick={() => {
                setSearch("");
                change({ search: null, page: null });
              }}
            >
              Clear
            </button>
          )}
        </form>
      )}

      {error && (
        <div className="notice" role="alert">
          {error}
        </div>
      )}

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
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
              <ListRow key={idOf(model, row)} model={model} columns={columns} row={row} />
            ))}
            {page && page.results.length === 0 && (
              <tr className="none">
                <td colSpan={columns.length}>
                  {query.get("search") ? "Nothing matches that search." : `No ${model.name} yet.`}
                </td>
              </tr>
            )}
            {!page && !error && (
              <tr className="none">
                <td colSpan={columns.length}>Loading…</td>
              </tr>
            )}
          </tbody>
        </table>
      </div>

      {page && (page.previous || page.next) && (
        <footer className="pager">
          <span className="muted">
            {first !== null ? `${first}–${first + page.results.length - 1} of ${page.count.toLocaleString()}` : `Page ${number}`}
          </span>
          <button disabled={!page.previous} onClick={() => change({ page: String(number - 1) })}>
            Previous
          </button>
          <button disabled={!page.next} onClick={() => change({ page: String(number + 1) })}>
            Next
          </button>
        </footer>
      )}
    </>
  );
}

function ListRow({ model, columns, row }: { model: Model; columns: Field[]; row: Row }) {
  const target = href(model.slug, idOf(model, row));
  return (
    <tr onClick={() => (location.hash = target)}>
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
