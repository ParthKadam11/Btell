import type { ReactNode } from "react";
import { SiteHeader } from "./SiteHeader";

export function Page({ current, children }: { current: "home" | "matrix"; children: ReactNode }) {
  return (
    <div className="app-shell">
      <a className="skip-link" href="#main" onClick={(event) => {
        event.preventDefault();
        document.getElementById("main")?.focus();
      }}>Skip to main content</a>
      <SiteHeader current={current} />
      <main id="main" className="container page-main" tabIndex={-1}>
        {children}
      </main>
    </div>
  );
}

export function PageIntro({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="page-intro">
      <h1>{title}</h1>
      <p>{children}</p>
    </section>
  );
}
