import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "../theme";
import "../styles.css";
import "./browse.css";
import { Browse } from "./Browse";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Browse />
  </StrictMode>,
);
