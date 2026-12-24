import type { Config, Page, Row, Site } from "./types";

// The API is beside the page, wherever the site is served.
const base = new URL("api", document.baseURI).href;
const tokenKey = "gorf-admin-token";

export const token = {
  get: () => sessionStorage.getItem(tokenKey) ?? "",
  set: (value: string) => sessionStorage.setItem(tokenKey, value),
  clear: () => sessionStorage.removeItem(tokenKey),
};

/** What the server said when it refused a request. */
export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public fields: Record<string, string> = {},
  ) {
    super(message);
  }
}

// open is for what anyone may ask: it is sent without the token. A token
// the server no longer accepts, as after its secret has changed, would
// otherwise have even the sign-in page refused, with no way to sign in again.
async function request<T>(method: string, path: string, body?: unknown, open = false): Promise<T> {
  const headers: Record<string, string> = {};
  if (!open && token.get()) headers.Authorization = "Bearer " + token.get();
  if (body !== undefined) headers["Content-Type"] = "application/json";

  let reply: Response;
  try {
    reply = await fetch(base + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "The server could not be reached.");
  }
  const text = await reply.text();
  let parsed: unknown = null;
  try {
    parsed = text ? JSON.parse(text) : null;
  } catch {
    // Not JSON: the status says enough.
  }
  if (!reply.ok) {
    const problem = (parsed ?? {}) as { message?: string; fields?: Record<string, string> };
    throw new ApiError(reply.status, problem.message ?? `The server answered ${reply.status}.`, problem.fields);
  }
  return parsed as T;
}

const item = (slug: string, id: string) => `/${slug}/${encodeURIComponent(id)}`;

export const api = {
  config: () => request<Config>("GET", "/config", undefined, true),
  site: () => request<Site>("GET", ""),
  login: (username: string, password: string) =>
    request<{ token: string }>("POST", "/login", { username, password }, true),
  list: (slug: string, query: URLSearchParams) => request<Page>("GET", `/${slug}?${query}`),
  get: (slug: string, id: string) => request<Row>("GET", item(slug, id)),
  create: (slug: string, body: Row) => request<Row>("POST", `/${slug}`, body),
  update: (slug: string, id: string, body: Row) => request<Row>("PUT", item(slug, id), body),
  remove: (slug: string, id: string) => request<null>("DELETE", item(slug, id)),
  /** Sets something a form takes and never shows: a password. */
  secret: (slug: string, id: string, name: string, value: string) =>
    request<null>("PUT", `${item(slug, id)}/${name}`, { value }),
};
