// SPDX-License-Identifier: Apache-2.0
// Builds the grid frame-rate harness (bench/) into bench-dist. Not part
// of the app: pnpm bench:build, then the chrome-tagged TestGridFrameRate.
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  root: "bench",
  base: "./",
  build: { outDir: "../bench-dist", emptyOutDir: true, assetsInlineLimit: 0, chunkSizeWarningLimit: 2048 },
  plugins: [react(), tailwindcss()],
});
