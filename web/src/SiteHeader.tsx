import { Moon, Sun } from "lucide-react";
import { BrandMark } from "./BrandMark";
import { useTheme } from "./shared";
import { IconButton } from "./ui";

const homePath = import.meta.env.BASE_URL;
const matrixPath = `${import.meta.env.BASE_URL}matrix`;

export function SiteHeader({ current }: { current: "home" | "matrix" }) {
  const { setTheme, resolved } = useTheme();

  return (
    <header className="site-nav">
      <div className="container site-nav-inner">
        <a className="site-brand" href={homePath}>
          <BrandMark className="site-brand-mark" />
          <span>Btell</span>
        </a>
        <nav aria-label="Site">
          <a href={homePath} aria-current={current === "home" ? "page" : undefined}>Test your harness</a>
          <a href={matrixPath} aria-current={current === "matrix" ? "page" : undefined}>Published matrix</a>
        </nav>
        <IconButton className="theme-button"
          aria-label={resolved === "dark" ? "Switch to light theme" : "Switch to dark theme"}
          title={resolved === "dark" ? "Switch to light theme" : "Switch to dark theme"}
          onClick={() => setTheme(resolved === "dark" ? "light" : "dark")}>
          {resolved === "dark" ? <Sun size={18} aria-hidden="true" /> : <Moon size={18} aria-hidden="true" />}
        </IconButton>
      </div>
    </header>
  );
}
