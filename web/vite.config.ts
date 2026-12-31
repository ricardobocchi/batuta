import tailwindcss from "@tailwindcss/vite";
import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  // O build vai para dentro do servidor, que o embute no binário.
  build: { outDir: "../server/internal/webui/dist", emptyOutDir: true },
  // A documentação fica em docs/, fora da pasta do front.
  server: { fs: { allow: [".."] }, proxy: { "/api": "http://127.0.0.1:8090" } },
});
