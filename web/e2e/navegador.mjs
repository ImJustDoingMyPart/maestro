// Recorre la interfaz en un navegador de verdad (Chromium por
// playwright-core, sin bajar navegadores): cada pantalla carga sin errores
// en la consola, pasar de una a otra no recarga la aplicación y Atrás y
// Adelante vuelven a la pantalla anterior. Lo corre TestNavegador
// (web/navegador_test.go), que levanta los dos hubs y pasa por el entorno:
//   NAVEGADOR  el ejecutable de Chromium
//   HUB        un hub real con el servicio "web" y el usuario de USUARIO y CLAVE
//   DEMO       un hub en modo --demo
import { chromium } from "playwright-core";

const { NAVEGADOR, HUB, DEMO, USUARIO, CLAVE } = process.env;
const fallas = [];
const falla = (m) => fallas.push(m);
let donde = ""; // el paso en curso, para los mensajes

const browser = await chromium.launch({ executablePath: NAVEGADOR, headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  // Las respuestas con error se anotan con su URL; el mensaje de consola
  // que las acompaña ("Failed to load resource") no la dice.
  page.on("console", (m) => m.type() === "error" && !m.text().startsWith("Failed to load resource") && falla(`${donde}: consola: ${m.text()}`));
  page.on("response", (r) => r.status() >= 400 && falla(`${donde}: ${r.status()} en ${new URL(r.url()).pathname}`));
  page.on("pageerror", (e) => falla(`${donde}: excepción: ${e.message}`));
  page.on("dialog", (d) => {
    falla(`${donde}: diálogo inesperado: ${d.message()}`);
    d.dismiss();
  });

  // La marca vive en window: si una navegación recarga la página, se pierde.
  const marcar = () => page.evaluate(() => (window.__sinRecarga = true));
  const sinRecarga = async (que) => {
    if (!(await page.evaluate(() => window.__sinRecarga === true))) falla(`${que}: recargó la página`);
  };
  const esperarURL = async (que, path) => {
    try {
      await page.waitForURL((u) => u.pathname === path, { timeout: 5000 });
    } catch {
      falla(`${que}: la URL quedó en ${new URL(page.url()).pathname}, se esperaba ${path}`);
    }
  };
  const verTexto = async (que, texto) => {
    try {
      await page.getByText(texto, { exact: false }).first().waitFor({ timeout: 5000 });
    } catch {
      const hay = (await page.locator("main").innerText().catch(() => "")).replace(/\s+/g, " ").slice(0, 200);
      falla(`${que}: no apareció «${texto}»; la página dice «${hay}»`);
    }
  };

  // El hub real: login, cada sección del lateral y un servicio.
  donde = "login";
  await page.goto(HUB + "/login");
  await page.fill("#username", USUARIO);
  await page.fill("#password", CLAVE);
  await page.click("main form button[type=submit], form[action='/login'] button[type=submit]");
  await esperarURL("login", "/");
  await verTexto("portada", "Web de prueba");
  await marcar();

  for (const [path, texto] of [
    ["/hardware", "Hardware"],
    ["/discovered", "Descubiertos"],
    ["/hidden", "Ocultos"],
    ["/settings", "Idioma"],
    ["/export", "maestro.yaml"],
    ["/proposals", "Sin propuestas"],
  ]) {
    donde = path;
    // Exportar y Propuestas se abren desde Ajustes.
    if (path === "/proposals") {
      await page.locator('a[href="/settings"]:visible').first().click();
      await esperarURL(path, "/settings");
    }
    await page.locator(`a[href="${path}"]:visible`).first().click();
    await esperarURL(path, path);
    await verTexto(path, texto);
    await sinRecarga(path);
  }

  // Atrás vuelve a la pantalla anterior, sin recargar.
  donde = "atrás";
  await page.goBack();
  await esperarURL(donde, "/settings");
  await sinRecarga(donde);
  donde = "/";
  await page.locator('a[href="/"]:visible').first().click();
  await esperarURL(donde, "/");
  await verTexto(donde, "Web de prueba");
  await sinRecarga(donde);

  // La paleta: Ctrl+K, el nombre y Enter llevan al servicio sin recargar. El
  // foco tiene que estar en el buscador apenas se abre: si llega unos
  // milisegundos tarde, se pierden las primeras letras de quien escribe rápido.
  donde = "paleta";
  const enfocado = await page.evaluate(async () => {
    dispatchEvent(new KeyboardEvent("keydown", { key: "k", ctrlKey: true, bubbles: true }));
    await new Promise((listo) => setTimeout(listo, 0));
    return document.activeElement?.matches("[role=dialog] input") ?? false;
  });
  if (!enfocado) falla("paleta: al abrirse, el foco no está en el buscador");
  await page.keyboard.type("de prueba");
  await page.keyboard.press("Enter");
  await esperarURL(donde, "/services/web");
  await sinRecarga(donde);
  await page.goBack();
  await esperarURL(donde, "/");

  donde = "servicio";
  // La tarjeta abre el detalle, y de ahí "Abrir la página".
  await page.getByText("Web de prueba").first().click();
  await page.getByRole("link", { name: "Abrir la página" }).click();
  await esperarURL("servicio", "/services/web");
  await verTexto("servicio", "Un servicio externo no tiene logs");
  await sinRecarga("servicio");

  donde = "atrás";
  await page.goBack();
  await esperarURL("atrás", "/");
  await verTexto("atrás", "Web de prueba");
  await sinRecarga("atrás");

  donde = "adelante";
  await page.goForward();
  await esperarURL("adelante", "/services/web");
  await sinRecarga("adelante");

  // Recargar una pantalla interna la sirve entera (el hub da el shell).
  donde = "recarga";
  await page.reload();
  await verTexto("recarga", "Web de prueba");

  // El modo demo: las pantallas que sirve.
  for (const path of ["/", "/hardware", "/discovered", "/settings", "/proposals", "/proposals/1", "/muestrario"]) {
    donde = "demo " + path;
    const r = await page.goto(DEMO + path);
    if (!r || r.status() !== 200) falla(`${donde}: respondió ${r?.status()}`);
    await page.waitForLoadState("networkidle");
  }

  // Un stack con varios servicios mal dice cuántos y se despliega ahí mismo;
  // uno apagado a propósito no cuenta como problema.
  donde = "demo stack";
  await page.goto(DEMO + "/");
  await verTexto("stack", "3 of 4 services down");
  if (await page.getByText("stopped (exit 137)").count()) falla("stack: arranca desplegado");
  await page.getByRole("button", { name: "Services of Paperless" }).click();
  await verTexto("stack desplegado", "stopped (exit 137)");
  await page.reload();
  await verTexto("stack desplegado, al recargar", "stopped (exit 137)");
  await page.getByRole("tab", { name: /With problems/ }).click();
  if (await page.getByText("Frigate", { exact: true }).count()) falla("stack: Frigate apagado sale con problemas");
  // En el celular, uno detenido también se despliega en su grupo.
  const tamaño = page.viewportSize();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(DEMO + "/");
  await page.getByRole("button", { name: "Services of Frigate" }).click();
  await verTexto("stack detenido en el celular", "camera-watch");
  // Los que fallan salen una sola vez en Todos, y en su pestaña lo peor va primero.
  if ((await page.getByText("Paperless", { exact: true }).count()) !== 1) falla("celular: Paperless no sale una sola vez");
  await page.getByRole("tab", { name: /With problems/ }).click();
  const orden = await page.locator("[data-key]").allInnerTexts();
  if (orden.length < 2 || !orden.at(-1).includes("Immich")) falla("con problemas: Immich, degradado, no va después de los caídos: " + JSON.stringify(orden));
  if (tamaño) await page.setViewportSize(tamaño);

  // Una propuesta se lee sin abrir nada: el cambio va plegado, y el motivo
  // del rechazo se pide recién al tocar Rechazar.
  donde = "demo propuesta";
  await page.goto(DEMO + "/proposals/1");
  await verTexto("propuesta", "If you approve");
  if (await page.locator("main details[open]").count()) falla("propuesta: hay un detalle abierto de entrada");
  if (await page.locator("textarea").count()) falla("propuesta: el motivo del rechazo está a la vista sin tocar Rechazar");
  await page.getByRole("button", { name: "Reject" }).click();
  await page.locator("textarea").waitFor({ timeout: 5000 }).catch(() => falla("propuesta: Rechazar no pide el motivo"));
  await page.getByRole("button", { name: "Cancel" }).click();

  // La portada marca el servicio, su hoja muestra la propuesta y los botones
  // del pie miden lo mismo.
  donde = "demo propuesta en la portada";
  await page.goto(DEMO + "/");
  await page.locator("tr[data-key], [data-key]", { hasText: "Fix to review" }).first().click();
  const hoja = page.getByRole("dialog");
  await hoja.getByRole("link", { name: "Review" }).waitFor({ timeout: 5000 }).catch(() => falla("hoja: no muestra la propuesta"));
  const altos = await hoja.locator("footer [data-slot=button], footer [data-slot=dropdown-menu-trigger]").evaluateAll((bs) => bs.map((b) => b.offsetHeight));
  if (altos.length < 2 || new Set(altos).size !== 1) falla(`hoja: los botones del pie no miden lo mismo: ${altos}`);

  // El demo arranca en inglés; el selector de Ajustes pasa todo (lo que
  // dibuja la interfaz y lo que manda el hub) a castellano.
  donde = "idioma";
  await page.goto(DEMO + "/");
  await verTexto("en inglés", "With problems");
  await page.locator('a[href="/settings"]:visible').first().click();
  await page.getByRole("radio", { name: "Español" }).or(page.getByRole("button", { name: "Español" })).first().click();
  await verTexto("Ajustes en castellano", "Interfaz y avisos.");
  await page.locator('a[href="/"]:visible').first().click();
  await verTexto("en castellano", "Con problemas");
  // El nombre de un grupo: la descripción de un servicio no sirve, porque el
  // demo hace caer uno distinto cada 15 segundos y en su lugar va el motivo.
  await verTexto("datos del hub en castellano", "Archivos");
} catch (e) {
  // Lo que se cuelga suele ser consecuencia de una falla ya anotada: se
  // suma a la lista en vez de taparla.
  falla(`${donde}: ${e.message.split("\n").slice(0, 3).join(" ")}`);
} finally {
  await browser.close();
}

for (const f of fallas) console.log(f);
process.exit(fallas.length ? 1 : 0);
