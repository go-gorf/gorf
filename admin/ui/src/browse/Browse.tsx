import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { Footer } from "../Footer";
import { Logo } from "../Logo";
import { ThemeSwitch } from "../ThemeSwitch";
import { call, config, methodsOf, resolve, templateOf, token, type Document, type Operations, type Reply } from "./api";
import { Json, type LinkFor } from "./Json";
import { Writer } from "./Writer";

type Row = Record<string, unknown>;

// The browsable API: the page a browser gets for any route of the API. It
// asks for the same address as JSON, as whoever is signed in, and draws
// the reply, the list's filters and a form for each of the route's other
// methods from the project's OpenAPI document.
export function Browse() {
  const [doc, setDoc] = useState<Document | null>(null);
  const [failure, setFailure] = useState("");
  const [signingIn, setSigningIn] = useState<string | null>(null);

  useEffect(() => {
    call("GET", config.root + "/openapi.json").then(
      (got) => {
        const read = got.data as Document | null;
        if (read?.paths) setDoc(read);
        else setFailure("the list of routes could not be read");
      },
      (problem: Error) => setFailure(problem.message),
    );
  }, []);

  const path = location.pathname.replace(/\/+$/, "") || "/";
  const template = doc && path !== config.root ? templateOf(doc, path) : null;

  let page: ReactNode = <p className="muted">Loading…</p>;
  if (signingIn !== null) page = <SignIn reason={signingIn} />;
  else if (failure) {
    page = (
      <div className="panel">
        <p className="problem" role="alert">
          This page could not be drawn: {failure}
        </p>
      </div>
    );
  } else if (doc && template) {
    page = <Resource doc={doc} template={template} onSignIn={() => setSigningIn(`Sign in to use ${location.pathname}.`)} />;
  } else if (doc) page = <Index doc={doc} />;

  return (
    <div className="shell">
      <header className="topbar">
        <div className="browse-brand">
          <a className="brand" href={config.root}>
            <Logo size={30} />
            <span>{config.title}</span>
          </a>
          <span className="browse-tag">browsable API</span>
        </div>
        <div className="user-tools">
          <ThemeSwitch />
          {token.get() ? (
            <button
              className="on-bar"
              onClick={() => {
                token.clear();
                location.reload();
              }}
            >
              Sign out
            </button>
          ) : (
            <button className="on-bar" onClick={() => setSigningIn("")}>
              Sign in
            </button>
          )}
        </div>
      </header>
      <nav className="breadcrumbs" aria-label="Where you are">
        <Crumbs doc={doc} path={template ? path : ""} />
      </nav>
      <main className="page browse">{page}</main>
      <Footer />
    </div>
  );
}

/** The way back: the address, one link for each part that is a route. */
function Crumbs({ doc, path }: { doc: Document | null; path: string }) {
  const parts = path.split("/").filter(Boolean);
  if (parts.length === 0) return <span>API root</span>;
  let at = "";
  return (
    <>
      <a href={config.root}>API root</a>
      {parts.map((part) => {
        at += "/" + part;
        const name = decodeURIComponent(part);
        return (
          <span key={at}>
            {" › "}
            {doc && templateOf(doc, at) ? <a href={at}>{name}</a> : name}
          </span>
        );
      })}
    </>
  );
}

/** The API root: every route the project describes. */
function Index({ doc }: { doc: Document }) {
  const paths = Object.keys(doc.paths).sort();
  return (
    <>
      <header className="page-head">
        <div>
          <h1>{doc.info?.title || config.title}</h1>
          <p className="muted subtitle">The routes of this API. Open one to see what it answers and to try it.</p>
        </div>
      </header>
      <div className="table-wrap">
        <table className="results">
          <tbody>
            {paths.map((path) => (
              <tr key={path}>
                <td className="browse-path">{path.includes("{") ? path : <a href={path}>{path}</a>}</td>
                <td>
                  {methodsOf(doc.paths[path]).map((method) => (
                    <Method key={method} name={method} />
                  ))}
                </td>
                <td className="muted">{(Object.values(doc.paths[path])[0]?.tags ?? []).join(", ")}</td>
              </tr>
            ))}
            {paths.length === 0 && (
              <tr className="none">
                <td>No routes are described yet: register a ViewSet.</td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      <p className="muted browse-foot">
        Machine-readable: <a href={config.root + "/openapi.json"}>the OpenAPI document</a>.
      </p>
    </>
  );
}

function Method({ name }: { name: string }) {
  return <span className={"browse-method " + name}>{name}</span>;
}

/** The form that gets a token, or takes one. */
function SignIn({ reason }: { reason: string }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [pasted, setPasted] = useState("");
  const [problem, setProblem] = useState("");
  const done = (value: string) => {
    token.set(value);
    location.reload();
  };
  const byPassword = async (event: FormEvent) => {
    event.preventDefault();
    const reply = await call("POST", config.login, { email: username, username, password });
    const data = reply.data as { token?: string; message?: string } | null;
    if (reply.status < 300 && data?.token) return done(data.token);
    setProblem(data?.message || `Signing in failed (${reply.status}).`);
  };
  return (
    <>
      <header className="page-head">
        <div>
          <h1>Sign in</h1>
          <p className="muted subtitle">{reason || "Requests from this page are then made as you."}</p>
        </div>
      </header>
      <div className="panel browse-signin">
        {problem && (
          <p className="problem" role="alert">
            {problem}
          </p>
        )}
        {config.login && (
          <form onSubmit={byPassword}>
            <div className="field">
              <label htmlFor="signin-username">Username or email</label>
              <input id="signin-username" type="text" autoComplete="username" value={username} onChange={(e) => setUsername(e.target.value)} />
            </div>
            <div className="field">
              <label htmlFor="signin-password">Password</label>
              <input id="signin-password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
            </div>
            <div className="actions">
              <button className="primary">Sign in</button>
            </div>
          </form>
        )}
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (pasted.trim()) done(pasted.trim());
          }}
        >
          <div className="field">
            <label htmlFor="signin-token">{config.login ? "Or an access token" : "Access token"}</label>
            <input id="signin-token" type="text" autoComplete="off" placeholder="eyJ…" value={pasted} onChange={(e) => setPasted(e.target.value)} />
            <p className="hint">Sent as “Authorization: Bearer …” and kept until the browser is closed.</p>
          </div>
          <div className="actions">
            <button className={config.login ? undefined : "primary"}>Use this token</button>
          </div>
        </form>
      </div>
    </>
  );
}

interface ResourceProps {
  doc: Document;
  template: string;
  onSignIn: () => void;
}

/** The page of one route: what it answers, and its other methods. */
function Resource({ doc, template, onSignIn }: ResourceProps) {
  const operations: Operations = doc.paths[template];
  const isItem = template.endsWith("}");
  const here = location.pathname.replace(/\/$/, "");
  const [first, setFirst] = useState<Reply | null>(null);
  const [shown, setShown] = useState<{ reply: Reply; sent?: unknown } | null>(null);
  const [current, setCurrent] = useState<Row | null>(null);
  const writes = (["post", "put", "patch", "delete"] as const).filter((m) => operations[m]);
  const [tab, setTab] = useState(writes[0]);

  useEffect(() => {
    call("GET", location.pathname + location.search).then((reply) => {
      setFirst(reply);
      setShown({ reply });
      if (reply.status < 300 && isItem) setCurrent(reply.data as Row);
    });
  }, [isItem]);

  const itemTemplate = Object.keys(doc.paths).find(
    (path) => path.startsWith(template + "/{") && path.split("/").length === template.split("/").length + 1,
  );
  const linkFor: LinkFor = (key, value) => (!isItem && itemTemplate && key === "id" ? here + "/" + encodeURIComponent(value) : null);

  const onReply = (reply: Reply, sent?: unknown) => {
    setShown({ reply, sent });
    if ((reply.method === "PUT" || reply.method === "PATCH") && reply.status < 400 && reply.data) setCurrent(reply.data as Row);
  };

  const listed = first?.data as { next?: string | null; previous?: string | null; count?: number } | null;
  const paged = listed !== null && typeof listed === "object" && ("next" in listed || "previous" in listed);
  const to = (address: string) => {
    const url = new URL(address, location.href);
    return url.pathname + url.search;
  };

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{operations.get?.summary || template}</h1>
          <p className="muted subtitle">{template}</p>
        </div>
      </header>

      <div className="panel browse-panel">
        <h2>Reply</h2>
        {shown ? <Shown {...shown} allowed={methodsOf(operations).join(", ")} linkFor={linkFor} created={itemTemplate ? here : null} onSignIn={onSignIn} /> : <p className="muted">Loading…</p>}
      </div>

      {paged && listed && (
        <div className="pager browse-pager">
          {listed.previous ? <a href={to(listed.previous)}>← Previous</a> : <span className="muted">← Previous</span>}
          {listed.next ? <a href={to(listed.next)}>Next →</a> : <span className="muted">Next →</span>}
          {typeof listed.count === "number" && <span className="muted">{listed.count} in all</span>}
        </div>
      )}

      <Filters doc={doc} operations={operations} />

      {first && writes.length > 0 && (
        <div className="panel browse-panel">
          <h2>Try it</h2>
          <div className="browse-tabs" role="tablist">
            {writes.map((m) => (
              <button key={m} type="button" role="tab" aria-selected={tab === m} onClick={() => setTab(m)}>
                <Method name={m.toUpperCase()} />
              </button>
            ))}
          </div>
          {writes.map((m) => (
            <div key={m} hidden={tab !== m}>
              {m === "delete" ? (
                <>
                  <p className="muted">Deletes this object. It cannot be undone.</p>
                  <button
                    className="danger"
                    onClick={async () => {
                      if (confirm(`Delete ${location.pathname}?`)) onReply(await call("DELETE", location.pathname));
                    }}
                  >
                    DELETE
                  </button>
                </>
              ) : (
                <Writer doc={doc} method={m.toUpperCase()} operation={operations[m]!} current={m === "post" ? null : current} onReply={onReply} />
              )}
            </div>
          ))}
        </div>
      )}
    </>
  );
}

interface ShownProps {
  reply: Reply;
  sent?: unknown;
  allowed: string;
  linkFor: LinkFor;
  /** Where a new object's own page is: this address and its id. */
  created: string | null;
  onSignIn: () => void;
}

/** A reply: the request, how it went and what came back. */
function Shown({ reply, sent, allowed, linkFor, created, onSignIn }: ShownProps) {
  const ok = reply.status < 400;
  const made = reply.method === "POST" && reply.status === 201 && created ? (reply.data as Row | null)?.id : null;
  const up = location.pathname.replace(/\/[^/]+\/?$/, "") || "/";
  return (
    <>
      <div className="browse-request">
        <Method name={reply.method} />
        <span className="browse-url">{reply.url}</span>
        {/* A plain link carries the sign-in only when it is shared. */}
        {reply.method === "GET" && (config.sessionCookie || !token.get()) && <a href={reply.url + (reply.url.includes("?") ? "&" : "?") + "format=json"}>as JSON</a>}
      </div>
      <div className="browse-meta">
        <span className={ok ? "browse-ok" : "browse-bad"}>
          HTTP {reply.status} {reply.statusText}
        </span>
        <br />
        Allow: {allowed}
        <br />
        Content-Type: {reply.type || "none"}
      </div>
      {sent !== undefined && (
        <details className="browse-sent">
          <summary className="muted">What was sent</summary>
          <pre className="browse-json">
            <Json value={sent} />
          </pre>
        </details>
      )}
      <pre className="browse-json" aria-label="The reply">
        {reply.data === null ? (
          <span className="b">(no content)</span>
        ) : typeof reply.data === "string" ? (
          reply.data
        ) : (
          <Json value={reply.data} linkFor={reply.method === "GET" ? linkFor : null} />
        )}
      </pre>
      {reply.status === 401 && (
        <p className="muted">
          This route wants to know who you are.{" "}
          <a
            href={location.pathname}
            onClick={(event) => {
              event.preventDefault();
              onSignIn();
            }}
          >
            Sign in
          </a>
          .
        </p>
      )}
      {made != null && (
        <p className="muted">
          Created: <a href={`${created}/${encodeURIComponent(String(made))}`}>{`${created}/${made}`}</a>
        </p>
      )}
      {reply.method === "DELETE" && ok && (
        <p className="muted">
          Deleted. Back to <a href={up}>{up}</a>.
        </p>
      )}
    </>
  );
}

/** Search, ordering, filters and paging, from the list's query parameters. */
function Filters({ doc, operations }: { doc: Document; operations: Operations }) {
  const params = (operations.get?.parameters ?? []).filter((p) => p.in === "query");
  const [held, setHeld] = useState<Record<string, string>>(() => {
    const query = new URLSearchParams(location.search);
    return Object.fromEntries(params.map((p) => [p.name, query.get(p.name) ?? ""]));
  });
  if (params.length === 0) return null;
  const submit = (event: FormEvent) => {
    event.preventDefault();
    const next = new URLSearchParams();
    for (const p of params) if (held[p.name] !== "") next.set(p.name, held[p.name]);
    const text = next.toString();
    location.assign(location.pathname + (text ? "?" + text : ""));
  };
  return (
    <form className="panel browse-panel" onSubmit={submit}>
      <h2>Search, order and filter</h2>
      <div className="browse-grid">
        {params.map((p) => {
          const schema = resolve(doc, p.schema);
          const id = "query-" + p.name;
          const set = (value: string) => setHeld((all) => ({ ...all, [p.name]: value }));
          return (
            <div className="field" key={p.name} title={p.description}>
              <label htmlFor={id}>{p.name}</label>
              {schema.type === "boolean" ? (
                <select id={id} value={held[p.name]} onChange={(e) => set(e.target.value)}>
                  <option value="">any</option>
                  <option value="true">true</option>
                  <option value="false">false</option>
                </select>
              ) : (
                <input
                  id={id}
                  type={schema.type === "integer" || schema.type === "number" ? "number" : "text"}
                  value={held[p.name]}
                  onChange={(e) => set(e.target.value)}
                />
              )}
            </div>
          );
        })}
      </div>
      <div className="actions">
        <button className="primary">GET</button>
        {location.search && <a href={location.pathname}>Clear</a>}
      </div>
    </form>
  );
}
