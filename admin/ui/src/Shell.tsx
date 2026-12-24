import { useCallback, useState } from "react";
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

// The frame around every page: the models on the left, the page on the
// right, and a line at the bottom that says what just happened.
export function Shell({ site, onSignOut, onSessionEnded }: Props) {
  const route = useRoute();
  const [toast, setToast] = useState("");
  const model = site.models.find((m) => m.slug === route.slug);

  const say = useCallback((message: string) => {
    setToast(message);
    window.setTimeout(() => setToast((current) => (current === message ? "" : current)), 3500);
  }, []);

  return (
    <div className="shell">
      <aside className="sidebar">
        <a className="brand" href={href()}>
          <Logo size={30} />
          <span>{site.title}</span>
        </a>
        <div className="nav-label">Models</div>
        <nav>
          {site.models.map((m) => (
            <a key={m.slug} href={href(m.slug)} className={m.slug === route.slug ? "current" : undefined}>
              {m.name}
            </a>
          ))}
          {site.models.length === 0 && <span className="muted nav-empty">None registered</span>}
        </nav>
        <ThemeSwitch />
        <div className="account">
          <div className="avatar" aria-hidden="true">
            {(site.user || "?").charAt(0).toUpperCase()}
          </div>
          <div className="who" title={site.user}>
            {site.user || "Not signed in"}
          </div>
          <button className="quiet" onClick={onSignOut}>
            Sign out
          </button>
        </div>
      </aside>

      <main className="page">
        {!model && <Home site={site} onSessionEnded={onSessionEnded} />}
        {model && route.id === null && (
          <ModelList key={model.slug} model={model} query={route.query} onSessionEnded={onSessionEnded} />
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

      {toast && (
        <div className="toast" role="status">
          {toast}
        </div>
      )}
    </div>
  );
}
