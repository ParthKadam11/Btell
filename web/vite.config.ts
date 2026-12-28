import { createReadStream, existsSync, promises as fs } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";
import type { Plugin } from "vite";
import react from "@vitejs/plugin-react";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const runs = path.join(root, "runs");

function captures(): Plugin {
  const middleware = (request: import("node:http").IncomingMessage, response: import("node:http").ServerResponse, next: () => void) => {
    const pathname = (request.url ?? "").split("?")[0];
    const historical = pathname.startsWith("/Btell/history/files/");
    const prefix = historical ? "/Btell/history/files/" : "/Btell/runs/";
    const runs = historical ? path.join(root, "history", "files") : path.join(root, "runs");
    if (!pathname.startsWith(prefix)) return next();
    let relative: string;
    try {
      relative = decodeURIComponent(pathname.slice(prefix.length));
    } catch {
      response.statusCode = 400;
      response.end();
      return;
    }
    const file = path.resolve(runs, relative);
    const within = path.relative(runs, file);
    if (within.startsWith("..") || path.isAbsolute(within) || !existsSync(file)) {
      response.statusCode = 404;
      response.end();
      return;
    }
    fs.stat(file).then((stat) => {
      if (!stat.isFile()) {
        response.statusCode = 404;
        response.end();
        return;
      }
      response.setHeader("Content-Type", "text/plain; charset=utf-8");
      createReadStream(file).pipe(response);
    }).catch(() => {
      response.statusCode = 404;
      response.end();
    });
  };
  return {
    name: "serve-archived-captures",
    configureServer(server) { server.middlewares.use(middleware); },
    configurePreviewServer(server) { server.middlewares.use(middleware); },
  };
}

export default defineConfig({
  plugins: [react(), captures()],
  base: "/Btell/",
  build: {
    outDir: "dist",
  },
});
