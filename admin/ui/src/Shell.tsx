import { useCallback, useEffect, useState } from "react";
import { Home } from "./Home";
import { Logo } from "./Logo";
import { ModelForm } from "./ModelForm";
import { ModelList } from "./ModelList";
import { ThemeSwitch } from "./ThemeSwitch";
import { href, useRoute } from "./router";
import type { Site } from "./types";

interface Props {
  site: Site;
  onSignOut: () => void;
  onSessionEnded: () => void;
}

const navKey = "gorf-admin-nav";

// The frame around every page, laid out as Django's admin is: a bar
// across the top with the site's name and who is signed in, the way back
// under it, the models down the left, and the page beside them.
export function Shell({ site, onSignOut, onSessionEnded }: Props) {
  const route = useRoute();
  const [message, setMessage] = useState("");
  const [filter, setFilter] = useState("");
  const [open, setOpen] = useState(() => localStorage.getItem(navKey) !== "closed");
  const model = site.models.find((m) => m.slug === route.slug);

  const say = useCallback((message: string) => {
    setMessage(message);
    window.setTimeout(() => setMessage((current) => (current === message ? "" : current)), 8000);
  }, []);

  // The tab says where you are, as Django's does.
  useEffect(() => {
    const name = model?.name.toLowerCase();
    const page = !model
      ? "Site administration"
      : route.id === null
        ? `Select ${name} to change`
        : route.id === "new"
          ? `Add ${name}`
          : `Change ${name}`;
    document.title = `${page} | ${site.title}`;
  }, [model, route.id, site.title]);

  const toggle = () => {
    localStorage.setItem(navKey, open ? "closed" : "open");
    setOpen(!open);
  };

  const wanted = filter.trim().toLowerCase();
  const shown = site.models.filter((m) => m.name.toLowerCase().includes(wanted));

  return (
    <div className="shell">
      <header className="topbar">
        <a className="brand" href={href()}>
          <Logo size={30} />
          <span>{site.title}</span>
        </a>
        <div className="user-tools">
          {site.user && (
            <span className="welcome">
              Welcome, <strong title={site.user}>{site.user}</strong>
            </span>
          )}
          <ThemeSwitch />
          <button className="on-bar" onClick={onSignOut}>
            Log out
          </button>
        </div>
      </header>

      <nav className="breadcrumbs" aria-label="Where you are">
        <a href={href()}>Home</a>
        {model && (
          <>
            <span aria-hidden="true">›</span>
            {route.id === null ? <span>{model.name}</span> : <a href={href(model.slug)}>{model.name}</a>}
          </>
        )}
        {model && route.id !== null && (
          <>
            <span aria-hidden="true">›</span>
            <span>{route.id === "new" ? "Add" : route.id}</span>
          </>
        )}
      </nav>

      <div className={open ? "body" : "body nav-closed"}>
        <aside className="sidebar" aria-label="Models">
          <button
            className="nav-toggle"
            onClick={toggle}
            aria-expanded={open}
            title={open ? "Hide the list of models" : "Show the list of models"}
          >
            <span aria-hidden="true">{open ? "«" : "»"}</span>
            <span className="sr">{open ? "Hide the list of models" : "Show the list of models"}</span>
          </button>
          {open && (
            <>
              <input
                type="search"
                className="nav-filter"
                placeholder="Start typing to filter…"
                aria-label="Filter the models"
                value={filter}
                onChange={(e) => setFilter(e.target.value)}
              />
              <div className="module">
                <div className="module-title">Models</div>
                {shown.map((m) => (
                  <div key={m.slug} className={m.slug === route.slug ? "module-row current" : "module-row"}>
                    <a href={href(m.slug)}>{m.name}</a>
                    {m.can?.add !== false && (
                      <a className="add" href={href(m.slug, "new")} aria-label={`Add ${m.name}`}>
                        <span aria-hidden="true">+</span> Add
                      </a>
                    )}
                  </div>
                ))}
                {shown.length === 0 && (
                  <div className="module-row muted">{site.models.length === 0 ? "None registered" : "No model matches"}</div>
                )}
              </div>
            </>
          )}
        </aside>

        <main className="page">
          {message && (
            <div className="message" role="status">
              <span aria-hidden="true">✓</span>
              <span>{message}</span>
              <button className="dismiss" aria-label="Dismiss" onClick={() => setMessage("")}>
                ×
              </button>
            </div>
          )}
          {!model && <Home site={site} onSessionEnded={onSessionEnded} />}
          {model && route.id === null && (
            <ModelList key={model.slug} model={model} query={route.query} say={say} onSessionEnded={onSessionEnded} />
          )}
          {model && route.id !== null && (
            <ModelForm
              key={model.slug + "/" + route.id}
              model={model}
              id={route.id === "new" ? null : route.id}
              say={say}
              onSessionEnded={onSessionEnded}
            />
          )}
        </main>
      </div>
    </div>
  );
}
