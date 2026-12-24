import { session } from "../session";

// What the page is told by Go, and how it talks to the API it shows.

export interface Config {
  title: string;
  /** Where the API root and the page's copy of the OpenAPI document are. */
  root: string;
  /** A route that signs in with a username and password, if there is one. */
  login: string;
  /** Whether the sign-in is shared with the project's other pages. */
  sessionCookie: boolean;
}

export const config: Config = JSON.parse(document.getElementById("config")!.textContent ?? "{}");

export const token = session("gorf-browse-token");
token.share(config.sessionCookie);

export interface Reply {
  method: string;
  url: string;
  status: number;
  statusText: string;
  type: string;
  /** The reply's JSON, its text when it is not JSON, or null when empty. */
  data: unknown;
}

/** call sends a request as the page's user and reads the reply. */
export async function call(method: string, url: string, body?: unknown): Promise<Reply> {
  const headers: Record<string, string> = { Accept: "application/json" };
  const bearer = token.get();
  if (bearer) headers.Authorization = "Bearer " + bearer;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const reply = await fetch(url, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await reply.text();
  let data: unknown = null;
  try {
    data = text === "" ? null : JSON.parse(text);
  } catch {
    data = text;
  }
  return { method, url, status: reply.status, statusText: reply.statusText, type: reply.headers.get("Content-Type") ?? "", data };
}

// The parts of an OpenAPI document the page reads.

export interface Schema {
  $ref?: string;
  type?: string;
  format?: string;
  nullable?: boolean;
  readOnly?: boolean;
  enum?: string[];
  properties?: Record<string, Schema>;
  required?: string[];
  "x-gorf-text"?: boolean;
}

export interface Operation {
  summary?: string;
  tags?: string[];
  parameters?: { name: string; in: string; description?: string; schema?: Schema }[];
  requestBody?: { content?: Record<string, { schema?: Schema }> };
}

export type Operations = Partial<Record<"get" | "post" | "put" | "patch" | "delete", Operation>>;

export interface Document {
  info?: { title?: string };
  paths: Record<string, Operations>;
}

/** resolve follows a $ref of the document. */
export function resolve(doc: Document, schema?: Schema): Schema {
  if (!schema?.$ref) return schema ?? {};
  let at: unknown = doc;
  for (const key of schema.$ref.split("/").slice(1)) at = (at as Record<string, unknown> | undefined)?.[key];
  return (at as Schema) ?? {};
}

/** methodsOf lists a route's methods in the order people expect them. */
export function methodsOf(operations: Operations): string[] {
  return (["get", "post", "put", "patch", "delete"] as const).filter((m) => operations[m]).map((m) => m.toUpperCase());
}

/** templateOf finds the documented route an address is one of: /todos/{id} for /todos/3. */
export function templateOf(doc: Document, path: string): string | null {
  if (doc.paths[path]) return path;
  const found = Object.keys(doc.paths).find((template) => {
    const pattern = template
      .split("/")
      .map((part) => (/^\{.*\}$/.test(part) ? "[^/]+" : part.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")))
      .join("/");
    return new RegExp("^" + pattern + "$").test(path);
  });
  return found ?? null;
}
