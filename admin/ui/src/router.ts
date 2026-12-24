import { useEffect, useState } from "react";

// Where the user is, kept in the address after the #, so that a reload
// and the back button work without the server knowing the pages.
export interface Route {
  slug: string | null;
  id: string | null; // "new" for a new object
  query: URLSearchParams;
}

function parse(hash: string): Route {
  const [path, query = ""] = hash.replace(/^#\/?/, "").split("?");
  const [slug = "", id = ""] = path.split("/").map(decodeURIComponent);
  return { slug: slug || null, id: id || null, query: new URLSearchParams(query) };
}

export function useRoute(): Route {
  const [route, setRoute] = useState(() => parse(location.hash));
  useEffect(() => {
    const changed = () => setRoute(parse(location.hash));
    window.addEventListener("hashchange", changed);
    return () => window.removeEventListener("hashchange", changed);
  }, []);
  return route;
}

export function href(slug?: string, id?: string, query?: URLSearchParams): string {
  let out = "#/";
  if (slug) out += encodeURIComponent(slug);
  if (slug && id) out += "/" + encodeURIComponent(id);
  const text = query?.toString();
  return text ? `${out}?${text}` : out;
}

export function go(slug?: string, id?: string, query?: URLSearchParams) {
  location.hash = href(slug, id, query);
}
