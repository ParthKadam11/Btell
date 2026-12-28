import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./styles.css";
import App from "./App";
import Drop from "./Drop";

const base = import.meta.env.BASE_URL;
const matrixKeys = ["q", "agent", "category", "result", "scope", "view", "required"];

function route() {
  const url = new URL(window.location.href);
  const rest = url.pathname.startsWith(base) ? url.pathname.slice(base.length).replace(/\/$/, "") : "";
  if (rest === "site" || rest.startsWith("site/")) {
    url.pathname = base;
    url.hash = "";
    window.location.replace(url);
    return null;
  }
  const matrixLink = url.hash.startsWith("#evidence=") || matrixKeys.some((key) => url.searchParams.has(key));
  if ((rest === "" || rest === "index.html") && matrixLink) {
    url.pathname = `${base}matrix`;
    window.location.replace(url);
    return null;
  }
  return rest === "matrix" || rest === "matrix/index.html" ? "matrix" : "drop";
}

const page = route();
if (page) {
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      {page === "matrix" ? <App /> : <Drop />}
    </StrictMode>,
  );
  if (page === "drop") {
    window.addEventListener("hashchange", () => { route(); });
  }
}
