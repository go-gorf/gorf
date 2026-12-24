import { useEffect, useState } from "react";

// Where the user is, kept in the address: /admin/todo/3?page=2. The
// server answers every address under the site with the same page, and
// the page reads the rest, so a reload, a link and the back button work.
export interface Route {
  slug: string | null;
  id: string | null; // "new" for a new object
  query: URLSearchParams;
}

/** root is where the site is served, without a slash at its end: "/admin". */
const root = new URL(document.baseURI).pathname.replace(/\/+$/, "");

/** inSite reports whether a path is one of the site's pages. */
function inSite(path: string): boolean {
  return path === root || path.startsWith(root + "/");
}

function parse(): Route {
  const path = inSite(location.pathname) ? location.pathname.slice(root.length) : "";
  const [slug = "", id = ""] = path.split("/").filter(Boolean).map(decodeURIComponent);
  return { slug: slug || null, id: id || null, query: new URLSearchParams(location.search) };
}

// Told when the address changes without the browser loading a page.
const moved = "gorf-admin-moved";

/** navigate goes to an address of the site without loading the page again. */
export function navigate(address: string) {
  const here = location.pathname + location.search;
  if (address !== here) {
    history.pushState(null, "", address);
    window.scrollTo(0, 0);
  }
  window.dispatchEvent(new Event(moved));
}

/** ownLink is the address a click on a link of the site should go to, if it is one. */
function ownLink(event: MouseEvent): string | null {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
    return null;
  }
  const link = (event.target as Element | null)?.closest?.("a[href]") as HTMLAnchorElement | null;
  if (!link || link.target || link.hasAttribute("download") || link.origin !== location.origin) return null;
  if (!inSite(link.pathname)) return null;
  const rest = link.pathname.slice(root.length);
  if (rest.startsWith("/api/") || rest.startsWith("/assets/")) return null;
  return link.pathname + link.search;
}

export function useRoute(): Route {
  const [route, setRoute] = useState(parse);
  useEffect(() => {
    const changed = () => setRoute(parse());
    // A link of the site's own is followed here, not by the browser,
    // which would load everything again.
    const clicked = (event: MouseEvent) => {
      const address = ownLink(event);
      if (address === null) return;
      event.preventDefault();
      navigate(address);
    };
    window.addEventListener("popstate", changed);
    window.addEventListener(moved, changed);
    document.addEventListener("click", clicked);
    return () => {
      window.removeEventListener("popstate", changed);
      window.removeEventListener(moved, changed);
      document.removeEventListener("click", clicked);
    };
  }, []);
  return route;
}

/** href is the address of a page of the site: /admin/todo/3?page=2. */
export function href(slug?: string, id?: string, query?: URLSearchParams): string {
  let out = root;
  if (slug) out += "/" + encodeURIComponent(slug);
  if (slug && id) out += "/" + encodeURIComponent(id);
  const text = query?.toString();
  return (out || "/") + (text ? `?${text}` : "");
}

export function go(slug?: string, id?: string, query?: URLSearchParams) {
  navigate(href(slug, id, query));
}
