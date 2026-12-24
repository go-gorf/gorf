import { useEffect, useState } from "react";
import { api, ApiError } from "./api";
import { href } from "./router";
import type { Site } from "./types";

// The first page, Django's "Site administration": every model with how
// many objects it has and the ways in.
export function Home({ site, onSessionEnded }: { site: Site; onSessionEnded: () => void }) {
  const [counts, setCounts] = useState<Record<string, number>>({});

  useEffect(() => {
    let current = true;
    for (const model of site.models) {
      api
        .list(model.slug, new URLSearchParams({ page_size: "1" }))
        .then((page) => {
          // A store that does not count leaves the number out.
          const count = page.count;
          if (current && count !== undefined) setCounts((c) => ({ ...c, [model.slug]: count }));
        })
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
        <h1>Site administration</h1>
      </header>
      {site.models.length === 0 ? (
        <div className="empty">
          <h2>Nothing to manage yet</h2>
          <p className="muted">
            Either no model is registered (<code>admin.Register(site, repo)</code>) or you have no permission to
            view any.
          </p>
        </div>
      ) : (
        <div className="module wide">
          <div className="module-title">Models</div>
          <table className="index">
            <tbody>
              {site.models.map((model) => (
                <tr key={model.slug}>
                  <th scope="row">
                    <a href={href(model.slug)}>{model.name}</a>
                  </th>
                  <td className="count">{model.slug in counts ? counts[model.slug].toLocaleString() : ""}</td>
                  <td className="link">
                    {model.can?.add !== false && (
                      <a className="add" href={href(model.slug, "new")}>
                        <span aria-hidden="true">+</span> Add
                      </a>
                    )}
                  </td>
                  <td className="link">
                    <a className="change" href={href(model.slug)}>
                      {model.can?.change !== false ? "✎ Change" : "View"}
                    </a>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
