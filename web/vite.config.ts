import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [svelte()],
  // dist/.gitkeep must survive: Go embeds the folder even before a build.
  // Inlined assets become data: URLs, which the panel's security policy blocks.
  build: { emptyOutDir: false, target: "es2022", assetsInlineLimit: 0 },
  server: { proxy: { "/api": { target: "http://127.0.0.1:8080", ws: true } } },
});
