// SPDX-License-Identifier: Apache-2.0
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import wails from "@wailsio/runtime/plugins/vite";
import { defineConfig, type Plugin } from "vitest/config";

// Content Security Policy of the built app (handoff section 11: the
// webview loads only bundled assets). It is added to production builds
// only: the Vite dev server needs inline scripts and a websocket.
// style-src keeps 'unsafe-inline' because React style attributes
// (virtualised row positions, panel sizes) are inline styles; no script
// may be inline or remote, and nothing may be fetched from another
// origin.
export const contentSecurityPolicy = [
  "default-src 'self'",
  "script-src 'self'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data:",
  "font-src 'self'",
  "connect-src 'self'",
  "object-src 'none'",
  "base-uri 'none'",
  "form-action 'none'",
  "frame-src 'none'",
].join("; ");

function csp(): Plugin {
  return {
    name: "content-security-policy",
    apply: "build",
    transformIndexHtml(html) {
      return html.replace(
        "<head>",
        `<head>\n    <meta http-equiv="Content-Security-Policy" content="${contentSecurityPolicy}" />`,
      );
    },
  };
}

export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  build: {
    // Fonts and images stay files in dist (no data: URLs needed), and
    // nothing is loaded from a CDN.
    assetsInlineLimit: 0,
    // One local bundle read from the binary; size warnings are for the web.
    chunkSizeWarningLimit: 1024,
  },
  plugins: [react(), tailwindcss(), wails("./bindings"), csp()],
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{ts,tsx}"],
    setupFiles: ["src/test/setup.ts"],
  },
});
