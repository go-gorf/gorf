import { useEffect, useState } from "react";
import { api, ApiError } from "./api";
import { plural } from "./format";
import { href } from "./router";
import type { Site } from "./types";

// The first page: every model with how many objects it has.
export function Home({ site, onSessionEnded }: { site: Site; onSessionEnded: () => void }) {
  const [counts, setCounts] = useState<Record<string, number>>({});

  useEffect(() => {
    let current = true;
    for (const model of site.models) {
      api
        .list(model.slug, new URLSearchParams({ page_size: "1" }))
        .then((page) => current && setCounts((c) => ({ ...c, [model.slug]: page.count })))
        .catch((err) => {
          if (err instanceof ApiError && err.status === 401) onSessionEnded();
        });
    }
    return () => {
      current = false;
    };
  }, [site, onSessionEnded]);

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{site.title}</h1>
          <p className="muted">{site.user ? `Signed in as ${site.user}` : "Manage this project's data."}</p>
        </div>
      </header>
      {site.models.length === 0 ? (
        <div className="empty">
          <h2>No models yet</h2>
          <p className="muted">
            Add one with <code>admin.Register(site, repo)</code>.
          </p>
        </div>
      ) : (
        <div className="cards">
          {site.models.map((model) => (
            <a key={model.slug} className="card" href={href(model.slug)}>
              <span className="card-name">{model.name}</span>
              <span className="card-count">
                {model.slug in counts ? plural(counts[model.slug], "object") : " "}
              </span>
            </a>
          ))}
        </div>
      )}
    </>
  );
}
