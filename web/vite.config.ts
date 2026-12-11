import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  base: "/app/",
  plugins: [tailwindcss()],
  build: {
    outDir: "../internal/management/ui",
    emptyOutDir: true,
    assetsInlineLimit: 0,
    manifest: "manifest.json",
    license: { fileName: "licenses.md" },
  },
});
