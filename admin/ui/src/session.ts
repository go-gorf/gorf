// Where a page keeps the token it signed in with.
//
// A project shares one sign-in among gorf's pages unless it has switched
// that off: the token is then in a cookie, which the browser sends with
// every request to the project for as long as it is open, so the admin,
// the browsable API and a plain link to the API all know who is asking.
// With sharing off the token is kept for the page's own tab only.

const cookieName = "gorf_token";

function cookie(): string {
  const found = document.cookie.split("; ").find((part) => part.startsWith(cookieName + "="));
  return found ? found.slice(cookieName.length + 1) : "";
}

function setCookie(value: string) {
  const secure = location.protocol === "https:" ? "; Secure" : "";
  const life = value === "" ? "; Max-Age=0" : "";
  document.cookie = `${cookieName}=${value}; Path=/; SameSite=Strict${secure}${life}`;
}

/** A token kept under key in the tab, or in the cookie once shared. */
export function session(key: string) {
  let shared = false;
  return {
    /** Said once the server has told the page whether sign-ins are shared. */
    share: (on: boolean) => {
      shared = on;
    },
    get: () => (shared ? cookie() : (sessionStorage.getItem(key) ?? "")),
    set: (value: string) => (shared ? setCookie(value) : sessionStorage.setItem(key, value)),
    clear: () => (shared ? setCookie("") : sessionStorage.removeItem(key)),
  };
}
