import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";
export default defineConfig({
  base: "/dashboard/sites/",
  plugins: [tailwindcss()],
  build: {
    outDir: "../web/ui/dist",
    emptyOutDir: true,
    cssCodeSplit: false,
    rolldownOptions: {
      output: { entryFileNames: "app.js", assetFileNames: "app[extname]" },
    },
  },
});
