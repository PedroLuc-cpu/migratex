import { defineConfig } from "vite";
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: 5173,
    strictPort: true,
    proxy: {
      "/api": {
        target: "http://127.0.0.1:8790",
        changeOrigin: true,
        configure(proxy) {
          proxy.on("proxyReq", (pedido, entrada) => {
            if (entrada.headers.origin === "http://127.0.0.1:5173")
              pedido.setHeader("Origin", "http://127.0.0.1:8790");
          });
        },
      },
    },
  },
});
