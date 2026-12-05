import react from "@vitejs/plugin-react";
import { defineConfig, type Plugin } from "vite";

// The server's CSP allows only same-origin fonts (design/DESIGN-LANGUAGE.md section 1a), so a font
// inlined as a data: URI is blocked in production. Every font is emitted as a file instead.
const fontFile = /\.(?:woff2?|ttf|otf|eot)$/i;
const inlinedFont = /data:(?:font\/|application\/(?:x-)?font|application\/vnd\.ms-fontobject)[\w+.-]*;base64,[A-Za-z0-9+/]/;

// Fails the build if a font reaches the bundle inline by any route (a raised limit, a `?inline` import).
function noInlinedFonts(): Plugin {
  return {
    name: "litara:no-inlined-fonts",
    apply: "build",
    enforce: "post",
    generateBundle(_options, bundle) {
      for (const file of Object.values(bundle)) {
        const content = file.type === "chunk" ? file.code : file.source;
        const text = typeof content === "string" ? content : new TextDecoder().decode(content);
        if (inlinedFont.test(text)) this.error(`${file.fileName} inlines a font as a data: URI, which the server's CSP blocks`);
      }
    },
  };
}

// Development proxies API traffic same-origin; no credentialed cross-origin
// access exists (ADR-0069).
export default defineConfig({
  plugins: [react(), noInlinedFonts()],
  server: {
    // Unit tests read the server's engine-profile constants to prove the two sides agree; never widened for `vite dev`.
    fs: process.env.VITEST ? { allow: ["../.."] } : undefined,
    // The development proxy keeps the browser same-origin: cookies and the CSRF header pass through unchanged.
    // LITARA_DEV_API points it at a server other than the default (the browser tests use their own).
    proxy: {
      "/api": process.env.LITARA_DEV_API ?? "http://127.0.0.1:8080",
      "/healthz": process.env.LITARA_DEV_API ?? "http://127.0.0.1:8080",
      "/readyz": process.env.LITARA_DEV_API ?? "http://127.0.0.1:8080",
      "/app-config.json": process.env.LITARA_DEV_API ?? "http://127.0.0.1:8080",
    },
  },
  build: {
    outDir: "dist",
    sourcemap: false,
    // undefined keeps Vite's default size limit for everything that is not a font.
    assetsInlineLimit: (filePath) => (fontFile.test(filePath) ? false : undefined),
  },
  test: { environment: "jsdom", include: ["src/**/*.test.{ts,tsx}"], setupFiles: ["src/test-setup.ts"] },
});
