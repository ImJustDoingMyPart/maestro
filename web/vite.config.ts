// Arma la interfaz (src/app) para el binario y la sirve en vivo para
// desarrollar.
//
// npm run build deja en static/gen/app/ main.js, nuevo.js, nuevo.css,
// uPlot.css (el CSS de los gráficos, que comparten las dos entradas) y los
// chunks que se cargan aparte (el editor de Compose con CodeMirror y los
// gráficos con uPlot, que se importan con import()). Esa carpeta se commitea y embed la
// mete en el binario: go build no necesita Node.
//
// npm run dev levanta Vite en el puerto 5173, que reemplaza en vivo el
// componente editado. Lo que no es la interfaz (las páginas como JSON, los
// eventos, el login, la API y los estáticos) se lo pasa al hub local, que
// tiene que estar corriendo en MAESTRO_HUB (por defecto 127.0.0.1:8090, el de maestro serve).
import { defineConfig, type ProxyOptions } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
import path from "node:path";

const hub = process.env.MAESTRO_HUB ?? "http://127.0.0.1:8090";
const base = "/static/gen/app/";

// toHub le pasa al hub todo lo que no sirve Vite. El shell de la
// aplicación (app.html) pide el bundle compilado; acá se lo cambia por el
// cliente de Vite y la entrada en vivo. El resto pasa tal cual, también
// los eventos (SSE), que no se acumulan.
const toHub: ProxyOptions = {
  target: hub,
  changeOrigin: true,
  selfHandleResponse: true,
  configure(proxy) {
    proxy.on("proxyReq", (req) => req.removeHeader("accept-encoding"));
    proxy.on("proxyRes", (res, _req, out) => {
      const html = (res.headers["content-type"] ?? "").startsWith("text/html");
      if (!html) {
        out.writeHead(res.statusCode ?? 502, res.headers);
        res.pipe(out);
        return;
      }
      const chunks: Buffer[] = [];
      res.on("data", (c: Buffer) => chunks.push(c));
      res.on("end", () => {
        // Cada shell pide su entrada armada (main en app.html, nuevo en
        // nuevo.html); en vivo va el fuente, que trae su CSS.
        let page = Buffer.concat(chunks).toString("utf8");
        for (const [entrada, fuente] of [
          ["main", "src/app/main.ts"],
          ["nuevo", "src/app/nuevo/main.ts"],
        ]) {
          page = page
            .replace(`<link rel="stylesheet" href="${base}${entrada}.css">`, "")
            .replace(
              `<script type="module" src="${base}${entrada}.js"></script>`,
              `<script type="module" src="${base}@vite/client"></script><script type="module" src="${base}${fuente}"></script>`,
            );
        }
        const headers = { ...res.headers };
        delete headers["content-length"];
        out.writeHead(res.statusCode ?? 502, headers);
        out.end(page);
      });
    });
  },
};

export default defineConfig({
  plugins: [tailwindcss(), svelte()],
  base,
  resolve: {
    alias: { $lib: path.resolve("src/app/lib") },
  },
  build: {
    outDir: "static/gen/app",
    emptyOutDir: true,
    target: "es2022",
    modulePreload: false,
    // Cada entrada lleva su CSS: la interfaz nueva (nuevo, con Tailwind)
    // no puede cargar en la de hoy (main, con Beer CSS), ni al revés.
    cssCodeSplit: true,
    rollupOptions: {
      input: { main: "src/app/main.ts", nuevo: "src/app/nuevo/main.ts" },
      output: {
        entryFileNames: "[name].js",
        chunkFileNames: "chunk-[hash].js",
        // El CSS sale con su nombre (nuevo.css, y uPlot.css, que comparten
        // las dos entradas), que es el que piden las plantillas; las
        // fuentes, con el suyo.
        assetFileNames: "[name][extname]",
      },
    },
  },
  server: {
    host: "127.0.0.1",
    port: 5173,
    strictPort: true,
    proxy: {
      // Bajo static/gen/app/ Vite sirve el código en vivo; todo lo demás
      // (páginas, JSON, eventos, login, API, maestro.css, fuentes) es del hub.
      "^/(?!static/gen/app/)": toHub,
    },
  },
});
