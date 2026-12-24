import { useState, type FormEvent } from "react";
import { api, ApiError, token } from "./api";
import { Logo } from "./Logo";
import { ThemeSwitch } from "./ThemeSwitch";
import type { Config } from "./types";

interface Props {
  config: Config;
  problem?: string;
  onSignedIn: () => void;
}

// The sign-in page. A site with a login asks for a username and password;
// one without asks for an access token made somewhere else.
export function Login({ config, problem, onSignedIn }: Props) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [pasted, setPasted] = useState("");
  const [error, setError] = useState(problem ?? "");
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError("");
    if (!config.password_login) {
      token.set(pasted.trim());
      return onSignedIn();
    }
    setBusy(true);
    try {
      const reply = await api.login(username, password);
      token.set(reply.token);
      onSignedIn();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Something went wrong.");
      setBusy(false);
    }
  }

  return (
    <main className="login">
      <div className="login-theme">
        <ThemeSwitch />
      </div>
      <form className="login-card" onSubmit={submit}>
        <Logo size={40} wide />
        <h1>{config.title}</h1>
        <p className="muted">Sign in to manage this project.</p>

        {error && (
          <div className="notice" role="alert">
            {error}
          </div>
        )}

        {config.password_login ? (
          <>
            <label htmlFor="username">Username or email</label>
            <input
              id="username"
              autoComplete="username"
              autoFocus
              required
              value={username}
              onChange={(e) => setUsername(e.target.value)}
            />
            <label htmlFor="password">Password</label>
            <input
              id="password"
              type="password"
              autoComplete="current-password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </>
        ) : (
          <>
            <label htmlFor="token">Access token</label>
            <input
              id="token"
              type="password"
              autoComplete="off"
              autoFocus
              required
              value={pasted}
              onChange={(e) => setPasted(e.target.value)}
            />
            <p className="hint">The token of a staff user. It is kept until the browser is closed.</p>
          </>
        )}

        <button className="primary wide" disabled={busy}>
          {busy ? "Signing in…" : "Sign in"}
        </button>
      </form>
      <p className="login-foot muted">Powered by gorf</p>
    </main>
  );
}
