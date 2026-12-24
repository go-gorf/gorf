import { useState } from "react";

// How the pages are coloured: as the system is, or as chosen here. The
// choice is kept in the browser, so it is still there on the next visit.
export type Theme = "auto" | "light" | "dark";

const key = "gorf-admin-theme";

function stored(): Theme {
  try {
    const value = localStorage.getItem(key);
    return value === "light" || value === "dark" ? value : "auto";
  } catch {
    return "auto"; // storage is switched off: follow the system
  }
}

function apply(theme: Theme) {
  if (theme === "auto") delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = theme;
}

// Applied as soon as the script loads, before anything is drawn.
apply(stored());

export function useTheme(): [Theme, (theme: Theme) => void] {
  const [theme, setTheme] = useState<Theme>(stored);
  const choose = (next: Theme) => {
    try {
      if (next === "auto") localStorage.removeItem(key);
      else localStorage.setItem(key, next);
    } catch {
      // Not kept, but it still holds for this visit.
    }
    apply(next);
    setTheme(next);
  };
  return [theme, choose];
}
