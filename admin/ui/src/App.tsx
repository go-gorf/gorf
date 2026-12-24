import { useCallback, useEffect, useState } from "react";
import { api, ApiError, token } from "./api";
import { Login } from "./Login";
import { Shell } from "./Shell";
import type { Config, Site } from "./types";

type State =
  | { at: "loading" }
  | { at: "failed"; message: string }
  | { at: "signed-out"; config: Config; problem?: string }
  | { at: "signed-in"; site: Site };

export function App() {
  const [state, setState] = useState<State>({ at: "loading" });

  // open finds out whether the token still lets us in.
  const open = useCallback(async () => {
    try {
      const config = await api.config();
      document.title = config.title;
      token.share(config.session_cookie);
      try {
        // Asked even without a token: a site may be open to everyone.
        setState({ at: "signed-in", site: await api.site() });
      } catch (err) {
        if (err instanceof ApiError && (err.status === 401 || err.status === 403)) {
          const had = token.get() !== "";
          token.clear();
          const problem = !had
            ? undefined
            : err.status === 403
              ? "This account is not allowed into the admin."
              : "Your session has ended. Sign in again.";
          return setState({ at: "signed-out", config, problem });
        }
        throw err;
      }
    } catch (err) {
      setState({ at: "failed", message: err instanceof Error ? err.message : "Something went wrong." });
    }
  }, []);

  useEffect(() => {
    void open();
  }, [open]);

  const signOut = useCallback(() => {
    token.clear();
    void open();
  }, [open]);

  switch (state.at) {
    case "loading":
      return <div className="center muted">Loading…</div>;
    case "failed":
      return (
        <div className="center">
          <div className="notice">{state.message}</div>
          <button onClick={() => void open()}>Try again</button>
        </div>
      );
    case "signed-out":
      return <Login config={state.config} problem={state.problem} onSignedIn={() => void open()} />;
    case "signed-in":
      return <Shell site={state.site} onSignOut={signOut} onSessionEnded={signOut} />;
  }
}
