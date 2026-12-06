// Pestaña Compose: editor del compose.yml y del .env, guardar con diff y
// confirmación, y los botones up/down/restart/pull con la salida en vivo.
//
// El contenido llega en <textarea> dentro de la página (html/template lo
// escapa); el editor se arma encima y los textarea quedan como fuente.

import { EditorState, Compartment, type Extension } from "@codemirror/state";
import {
  EditorView, keymap, lineNumbers, highlightActiveLine, highlightActiveLineGutter,
  drawSelection, highlightSpecialChars,
} from "@codemirror/view";
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import {
  indentOnInput, bracketMatching, foldGutter, foldKeymap, syntaxHighlighting,
  HighlightStyle, StreamLanguage, indentUnit,
} from "@codemirror/language";
import { searchKeymap, highlightSelectionMatches } from "@codemirror/search";
import { setDiagnostics, lintGutter } from "@codemirror/lint";
import { yaml } from "@codemirror/lang-yaml";
import { tags as t } from "@lezer/highlight";

import { Viewer, fillHeight } from "./viewer.ts";
import { dotenv } from "./dotenv.ts";
import { issuesFor, tabsToSpaces, type Issue } from "./issues.ts";
import type { AgentCheckResult, AgentErrorBody, AgentWriteResult, RunEnd, RunStarted } from "./app/lib/api.gen.ts";

// FileState es un archivo del editor (el compose o el .env).
interface FileState {
  name: string;
  path: string;
  hash: string; // vacío si el archivo no existe
  saved: string; // el texto como está en el disco
  state: EditorState;
  seq: number;
  timer: number;
  checked: string | null;
  issues: Issue[] | null;
  checkFail: string;
}

// Reply es lo que contesta el hub: el cuerpo de T si salió bien, o el de un
// error. Se distingue por el código, que TypeScript no ve: por eso todo es
// opcional.
type Reply<T> = Partial<T & AgentErrorBody>;

// checkDelay es la pausa sin teclear después de la cual se revisa el
// archivo con docker compose config.
const checkDelay = 1000;

// Colores de la paleta de Material 3 de Beer CSS: siguen al tema claro u
// oscuro y al color semilla sin tocar nada acá.
const theme = EditorView.theme({
  "&": {
    color: "var(--on-surface, var(--foreground))",
    backgroundColor: "var(--surface-container-lowest, var(--card))",
  },
  "&.cm-focused": { outline: "2px solid var(--primary)", outlineOffset: "-1px" },
  ".cm-content": { caretColor: "var(--primary)" },
  ".cm-cursor, .cm-dropCursor": { borderLeftColor: "var(--primary)" },
  ".cm-gutters": {
    backgroundColor: "var(--surface-container-low, var(--muted))",
    color: "var(--on-surface-variant, var(--muted-foreground))",
    border: "none",
  },
  ".cm-activeLine": { backgroundColor: "color-mix(in srgb, var(--primary) 6%, transparent)" },
  ".cm-activeLineGutter": { backgroundColor: "color-mix(in srgb, var(--primary) 12%, transparent)", color: "var(--on-surface, var(--foreground))" },
  "&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection": {
    backgroundColor: "color-mix(in srgb, var(--primary) 28%, transparent)",
  },
  ".cm-selectionMatch": { backgroundColor: "color-mix(in srgb, var(--tertiary, var(--foreground)) 20%, transparent)" },
  ".cm-searchMatch": { backgroundColor: "color-mix(in srgb, var(--tertiary, var(--foreground)) 30%, transparent)", outline: "1px solid var(--tertiary, var(--foreground))" },
  ".cm-searchMatch.cm-searchMatch-selected": { backgroundColor: "color-mix(in srgb, var(--tertiary, var(--foreground)) 55%, transparent)" },
  ".cm-matchingBracket": { backgroundColor: "color-mix(in srgb, var(--secondary, var(--muted-foreground)) 30%, transparent)", outline: "none" },
  ".cm-foldPlaceholder": { backgroundColor: "var(--surface-container-high, var(--muted))", color: "var(--on-surface-variant, var(--muted-foreground))", border: "none" },
  ".cm-panels": { backgroundColor: "var(--surface-container, var(--popover))", color: "var(--on-surface, var(--foreground))" },
  ".cm-panels.cm-panels-bottom": { borderTop: "1px solid var(--outline-variant, var(--border))" },
  ".cm-panel.cm-search": { padding: "0.5rem" },
  ".cm-panel.cm-search input, .cm-panel.cm-search button": { fontSize: "0.875rem" },
  ".cm-textfield": {
    backgroundColor: "var(--surface-container-lowest, var(--card))", color: "var(--on-surface, var(--foreground))",
    border: "1px solid var(--outline, var(--muted-foreground))", borderRadius: "0.25rem",
  },
  ".cm-button": {
    backgroundImage: "none", backgroundColor: "var(--secondary-container, var(--muted))",
    color: "var(--on-secondary-container, var(--foreground))", border: "none", borderRadius: "1rem", padding: "0.125rem 0.75rem",
  },
  // Problemas: subrayado ondulado y un punto en el margen, con los colores
  // de estado (los de CodeMirror vienen fijos en un SVG).
  ".cm-lintRange": { backgroundImage: "none", paddingBottom: "0", textDecoration: "underline wavy", textDecorationSkipInk: "none", textUnderlineOffset: "0.25rem" },
  ".cm-lintRange-error": { textDecorationColor: "var(--error, var(--mal))" },
  ".cm-lintRange-warning": { textDecorationColor: "var(--status-warn, var(--aviso))" },
  ".cm-lintRange-active": { backgroundColor: "color-mix(in srgb, var(--primary) 12%, transparent)" },
  ".cm-gutter-lint": { width: "1rem" },
  ".cm-gutter-lint .cm-gutterElement": { display: "flex", alignItems: "center", justifyContent: "center", padding: "0" },
  ".cm-lint-marker": { content: "normal", width: "0.5rem", height: "0.5rem", borderRadius: "50%" },
  ".cm-lint-marker-error": { backgroundColor: "var(--error, var(--mal))" },
  ".cm-lint-marker-warning": { backgroundColor: "var(--status-warn, var(--aviso))" },
  ".cm-tooltip": { backgroundColor: "var(--surface-container-high, var(--muted))", color: "var(--on-surface, var(--foreground))", border: "none", borderRadius: "0.5rem" },
  ".cm-tooltip-lint": { padding: "0.25rem 0", maxWidth: "min(32rem, 90vw)", fontFamily: "var(--font, var(--font-interfaz))" },
  ".cm-diagnostic": { padding: "0.25rem 0.75rem", borderLeftWidth: "0.25rem" },
  ".cm-diagnostic-error": { borderLeftColor: "var(--error, var(--mal))" },
  ".cm-diagnostic-warning": { borderLeftColor: "var(--status-warn, var(--aviso))" },
});

const highlight = HighlightStyle.define([
  { tag: [t.propertyName, t.definition(t.propertyName)], color: "var(--primary)" },
  { tag: [t.string, t.special(t.string)], color: "var(--tertiary, var(--foreground))" },
  { tag: [t.number, t.bool, t.null, t.atom], color: "var(--secondary, var(--muted-foreground))", fontWeight: "500" },
  { tag: [t.comment, t.lineComment], color: "var(--on-surface-variant, var(--muted-foreground))", fontStyle: "italic" },
  { tag: [t.labelName, t.meta, t.typeName, t.annotation, t.special(t.variableName)], color: "var(--secondary, var(--muted-foreground))" },
  { tag: [t.punctuation, t.separator, t.squareBracket, t.brace, t.operator], color: "var(--outline, var(--muted-foreground))" },
  { tag: t.keyword, color: "var(--primary)", fontWeight: "500" },
  { tag: t.invalid, color: "var(--error, var(--mal))" },
]);

const editable = new Compartment(); // se apaga mientras se guarda
const narrow = window.matchMedia("(max-width: 600px)");

function extensions(file: string, onChange: () => void): Extension[] {
  return [
    lintGutter(),
    lineNumbers(),
    highlightActiveLineGutter(),
    highlightSpecialChars(),
    history(),
    foldGutter(),
    drawSelection(),
    indentOnInput(),
    bracketMatching(),
    highlightActiveLine(),
    highlightSelectionMatches(),
    indentUnit.of("  "),
    EditorState.tabSize.of(2),
    keymap.of([...defaultKeymap, ...searchKeymap, ...historyKeymap, ...foldKeymap, indentWithTab]),
    file === "env" ? dotenv() : yaml(),
    syntaxHighlighting(highlight),
    theme,
    editable.of(EditorView.editable.of(true)),
    EditorView.updateListener.of((u) => { if (u.docChanged) onChange(); }),
    // YAML no acepta tabulaciones en la sangría: lo pegado llega con
    // espacios. (La tecla Tab ya indenta con espacios: indentUnit.)
    file === "env" ? [] : EditorView.clipboardInputFilter.of((text) => tabsToSpaces(text)),
    // En el celular las líneas largas siguen abajo: correr el editor de
    // costado esconde el principio de cada línea detrás de los números.
    narrow.matches ? EditorView.lineWrapping : [],
    EditorView.contentAttributes.of({ "aria-label": file === "env" ? ".env" : "compose.yml" }),
  ];
}

function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}

function el<K extends keyof HTMLElementTagNameMap>(tag: K, cls?: string, text?: string): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

// post manda JSON y devuelve [status, cuerpo]. Si la sesión venció, el hub
// redirige al login y la respuesta es HTML: eso se convierte en un error
// legible.
async function post<T>(url: string, body?: unknown): Promise<[number, Reply<T>]> {
  let res: Response;
  try {
    res = await fetch(url, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: "same-origin",
    });
  } catch {
    return [0, { error: "No se pudo hablar con el hub. ¿Hay conexión?" } as Reply<T>];
  }
  const type = res.headers.get("Content-Type") || "";
  if (!type.includes("application/json")) {
    return [res.status, { error: "La sesión venció o el hub contestó otra cosa. Recargá la página." } as Reply<T>];
  }
  return [res.status, await res.json()];
}

export class Compose {
  declare root: HTMLElement;
  declare ac: AbortController;
  declare base: string;
  declare msg: HTMLElement;
  declare saveBtn: HTMLButtonElement;
  declare revertBtn: HTMLButtonElement;
  declare pathEl: HTMLElement;
  declare diffDialog: HTMLDialogElement;
  declare downDialog: HTMLDialogElement;
  declare actionBtns: HTMLButtonElement[];
  declare busyNote: HTMLElement;
  declare checkEl: HTMLElement;
  declare issuesEl: HTMLElement;
  declare files: Record<string, FileState>;
  declare current: string;
  declare view: EditorView;
  declare output: HTMLElement;
  declare viewer: Viewer;
  declare hiddenTab: boolean;
  declare saving: boolean;
  // nuevo: la interfaz nueva (data-nuevo en la raíz). Sus elementos llevan
  // las clases de Tailwind: acá no se pisan, el estado va en data-*.
  declare nuevo: boolean;

  constructor(root: HTMLElement) {
    this.root = root;
    // Lo que se escucha afuera del editor se suelta en destroy().
    this.ac = new AbortController();
    this.base = root.dataset.base!;
    this.nuevo = root.hasAttribute("data-nuevo");
    this.msg = root.querySelector<HTMLElement>(".compose-msg")!;
    this.saveBtn = root.querySelector<HTMLButtonElement>("[data-save]")!;
    this.revertBtn = root.querySelector<HTMLButtonElement>("[data-revert]")!;
    this.pathEl = root.querySelector<HTMLElement>(".editor-path")!;
    this.diffDialog = (root.querySelector<HTMLDialogElement>(".diff-dialog") || document.querySelector<HTMLDialogElement>(".diff-dialog"))!;
    this.downDialog = (root.querySelector<HTMLDialogElement>(".down-dialog") || document.querySelector<HTMLDialogElement>(".down-dialog"))!;
    this.actionBtns = [...root.querySelectorAll<HTMLButtonElement>("[data-action]")];
    this.busyNote = root.querySelector<HTMLElement>(".compose-busy")!;
    this.checkEl = root.querySelector<HTMLElement>(".editor-check")!;
    this.issuesEl = root.querySelector<HTMLElement>(".editor-issues")!;

    // Un EditorState por archivo; la vista es una sola y se le cambia el
    // estado al cambiar de pestaña (así cada archivo guarda su historial
    // de deshacer).
    this.files = {};
    for (const ta of root.querySelectorAll<HTMLTextAreaElement>("textarea.editor-source")) {
      const name = ta.dataset.file!;
      // seq cuenta las ediciones, para descartar la respuesta de una
      // revisión de un texto que ya cambió; checked es el texto revisado e
      // issues lo que se encontró (null mientras no hay respuesta).
      const f: FileState = {
        name, path: ta.dataset.path!, hash: ta.dataset.hash!, saved: ta.value, state: null!,
        seq: 0, timer: 0, checked: null, issues: null, checkFail: "",
      };
      f.state = EditorState.create({
        doc: ta.value,
        extensions: extensions(name, () => { this.updateDirty(); this.scheduleCheck(name); }),
      });
      this.files[name] = f;
      ta.hidden = true;
    }
    this.current = "compose";
    this.view = new EditorView({ state: this.files.compose.state, parent: root.querySelector(".editor-host")! });

    this.output = root.querySelector<HTMLElement>(".run-output")!;
    this.viewer = new Viewer(this.output, {
      autoconnect: false,
      fit: false,
      onEnd: (data) => this.actionEnded(data),
    });

    this.bind();
    this.fitHeight();
    this.showFile("compose");
    if (root.dataset.run) this.watchRun(root.dataset.run, root.dataset.runName!);
    else if (root.hasAttribute("data-busy")) this.setBusy(true, true);
  }

  bind(): void {
    for (const tab of this.fileTabs()) {
      tab.addEventListener("click", () => this.showFile(tab.dataset.value!));
    }
    this.saveBtn.addEventListener("click", () => this.save());
    this.revertBtn.addEventListener("click", () => this.revert());
    this.msg.querySelector("[data-dismiss]")!.addEventListener("click", () => { this.msg.hidden = true; });

    // Ctrl+S / Cmd+S guarda en vez de bajar la página.
    const signal = this.ac.signal;
    document.addEventListener("keydown", (e) => {
      if (!this.hiddenTab && (e.ctrlKey || e.metaKey) && e.key === "s") {
        e.preventDefault();
        if (!this.saveBtn.disabled) this.save();
      }
    }, { signal });
    window.addEventListener("beforeunload", (e) => {
      if (this.dirtyFiles().length) e.preventDefault();
    }, { signal });
    window.addEventListener("resize", () => this.fitHeight(), { signal });

    for (const b of this.actionBtns) {
      b.addEventListener("click", () => {
        if (b.dataset.action === "down") this.confirmDown();
        else this.runAction(b.dataset.action!);
      });
    }
    for (const d of [this.diffDialog, this.downDialog]) {
      d.querySelector("[data-cancel]")!.addEventListener("click", () => d.close());
    }
  }

  // setVisible avisa que la pestaña se mostró u ocultó: al volver, el editor
  // y la salida se miden de nuevo.
  setVisible(on: boolean): void {
    this.hiddenTab = !on;
    if (!on) return;
    this.fitHeight();
    this.viewer.setVisible(true);
  }

  // fitHeight hace que el editor llegue hasta abajo, como el visor de logs,
  // dejando lugar para su pie.
  fitHeight(): void {
    if (this.hiddenTab) return;
    const foot = this.root.querySelector<HTMLElement>(".editor-bar")!;
    this.view.dom.style.height = fillHeight(this.view.dom, foot.offsetHeight + 8, 320) + "px";
    this.view.requestMeasure();
  }

  // fileTabs son los botones del selector de archivo.
  fileTabs(): NodeListOf<HTMLElement> {
    return this.root.querySelectorAll<HTMLElement>(".file-tabs [data-value]");
  }

  // dirty dice si hay cambios sin guardar (para no irse sin avisar).
  dirty(): boolean {
    return this.dirtyFiles().length > 0;
  }

  // destroy suelta el editor, el visor de la salida y lo que se escuchaba
  // afuera: la página se va sin recargar.
  destroy(): void {
    this.ac.abort();
    for (const f of Object.values(this.files)) clearTimeout(f.timer);
    this.viewer.destroy();
    this.view.destroy();
    for (const d of [this.diffDialog, this.downDialog]) if (d?.open) d.close();
  }

  // Archivos

  text(name: string): string {
    return name === this.current ? this.view.state.doc.toString() : this.files[name].state.doc.toString();
  }

  dirtyFiles(): string[] {
    return Object.keys(this.files).filter((n) => this.text(n) !== this.files[n].saved);
  }

  showFile(name: string): void {
    if (name !== this.current) {
      this.files[this.current].state = this.view.state;
      this.view.setState(this.files[name].state);
      this.current = name;
    }
    const f = this.files[name];
    this.pathEl.textContent = f.path + (f.hash ? "" : " (no existe: se crea al guardar)");
    this.updateDirty();
    if (!f.timer && f.checked !== this.text(name)) this.check(name);
    this.renderIssues();
  }

  // Revisión mientras se edita: después de una pausa, el mismo check que
  // usa Guardar (docker compose config en el agent, sin escribir nada).

  scheduleCheck(name: string): void {
    const f = this.files[name];
    f.seq++;
    clearTimeout(f.timer);
    f.timer = setTimeout(() => { f.timer = 0; this.check(name); }, checkDelay);
    if (name === this.current) this.renderIssues();
  }

  async check(name: string): Promise<void> {
    const f = this.files[name];
    const seq = f.seq;
    const content = this.text(name);
    const [status, res] = await post<AgentCheckResult>(`${this.base}/files/${name}/check`, { content });
    if (seq !== f.seq) return; // se siguió editando: ya viene otra revisión
    this.applyCheck(name, content, status, res);
  }

  // applyCheck guarda el resultado de un check del texto content y lo
  // marca en el editor.
  applyCheck(name: string, content: string, status: number, res: Reply<AgentCheckResult>): void {
    const f = this.files[name];
    f.checked = content;
    f.checkFail = "";
    if (status === 200 || status === 422) {
      f.issues = issuesFor({
        text: content, file: name, base: f.path.split("/").pop()!,
        error: status === 422 ? res.output || res.error : "",
        warnings: status === 200 ? res.warnings || [] : [],
      });
    } else {
      f.issues = null;
      f.checkFail = res.error || `el hub contestó ${status}`;
    }
    const diags = (f.issues || []).filter((i) => i.from !== undefined).map((i) => ({
      from: i.from!, to: i.to!, severity: i.severity, message: i.message,
    }));
    if (name === this.current) this.view.dispatch(setDiagnostics(this.view.state, diags));
    else f.state = f.state.update(setDiagnostics(f.state, diags)).state;
    if (name === this.current) this.renderIssues();
  }

  // renderIssues muestra, debajo del editor, cómo está el archivo actual y
  // la lista de problemas (en el celular no hay tooltips: la lista es la
  // forma de leerlos).
  renderIssues(): void {
    const f = this.files[this.current];
    const c = this.checkEl;
    const issues = f.issues || [];
    const errors = issues.filter((i) => i.severity === "error").length;
    const warns = issues.length - errors;
    let text: string, cls = "secondary-text";
    if (f.timer || f.checked !== this.text(this.current)) text = "Revisando…";
    else if (f.checkFail) { text = `No se pudo revisar: ${f.checkFail}`; cls = "reason degraded"; }
    else if (!issues.length) text = "Sin problemas";
    else {
      text = [errors && plural(errors, "error", "errores"), warns && plural(warns, "aviso", "avisos")].filter(Boolean).join(" · ");
      cls = "reason " + (errors ? "down" : "degraded");
    }
    if (this.nuevo) c.dataset.estado = cls.replace(/^reason /, "").replace("secondary-text", "");
    else c.className = "small-text editor-check " + cls;
    c.textContent = text;
    this.fillIssues(this.issuesEl, issues, true);
  }

  // fillIssues llena una caja de problemas (la de debajo del editor o la
  // del diálogo de guardar). Con jump, "Línea N" lleva a la línea.
  fillIssues(box: HTMLElement, issues: Issue[], jump: boolean): void {
    box.hidden = !issues.length;
    const errors = issues.some((i) => i.severity === "error");
    box.classList.toggle("down", errors);
    box.classList.toggle("degraded", !errors);
    box.dataset.estado = errors ? "down" : "degraded";
    const icon = box.querySelector(".issues-icon");
    if (icon) icon.textContent = errors ? "error" : "warning";
    const list = box.querySelector(".issues-list")!;
    list.replaceChildren();
    for (const i of issues) {
      const row = el("div", "issue");
      if (i.line) {
        let at: HTMLElement;
        if (jump) {
          at = el("a", "issue-line", `Línea ${i.line}`);
          (at as HTMLAnchorElement).href = "#";
          at.addEventListener("click", (e) => { e.preventDefault(); this.jumpTo(i.line!); });
        } else at = el("span", "issue-line", `Línea ${i.line}`);
        row.append(at, " ");
      }
      row.append(i.message);
      // En el diálogo de guardar, solo la explicación: el original está
      // en la lista de debajo del editor.
      if (jump && i.raw && i.raw !== i.message) row.append(el("div", "issue-raw", i.raw));
      list.append(row);
    }
  }

  jumpTo(line: number): void {
    const doc = this.view.state.doc;
    const l = doc.line(Math.min(line, doc.lines));
    this.view.dispatch({ selection: { anchor: l.from }, scrollIntoView: true });
    this.view.focus();
  }

  updateDirty(): void {
    const dirty = this.dirtyFiles();
    for (const tab of this.fileTabs()) {
      tab.classList.toggle("dirty", dirty.includes(tab.dataset.value!));
    }
    const cur = dirty.includes(this.current);
    this.saveBtn.disabled = !cur || this.saving;
    this.revertBtn.disabled = !cur || this.saving;
  }

  revert(): void {
    const f = this.files[this.current];
    this.view.dispatch({ changes: { from: 0, to: this.view.state.doc.length, insert: f.saved } });
  }

  setSaving(on: boolean): void {
    this.saving = on;
    this.view.dispatch({ effects: editable.reconfigure(EditorView.editable.of(!on)) });
    this.updateDirty();
  }

  // save valida primero (el agent corre docker compose config y devuelve
  // el diff), muestra el diff para confirmar, y recién ahí escribe.
  async save() {
    const name = this.current;
    const f = this.files[name];
    const content = this.view.state.doc.toString();
    this.setSaving(true);
    this.hideMessage();
    try {
      const [status, res] = await post<AgentCheckResult>(`${this.base}/files/${name}/check`, { content });
      if (status === 200 || status === 422) this.applyCheck(name, content, status, res);
      if (status === 422) return this.showMessage("error", "docker compose config rechazó el archivo: no se guardó. Los problemas están marcados en el editor y listados arriba.");
      if (status !== 200) return this.showError(res);
      if (!res.diff) return this.showMessage("info", "Sin cambios respecto de lo que hay en el disco.");
      if (!(await this.confirmDiff(f, res.diff, f.issues || []))) return;

      const [st2, saved] = await post<AgentWriteResult>(`${this.base}/files/${name}`, { content, hash: f.hash });
      if (st2 !== 200) return this.showError(saved, st2 === 409);
      f.hash = saved.hash!;
      f.saved = content;
      let text = `Se guardó ${f.path.split("/").pop()}.`;
      if (saved.commit) text += ` Commit ${saved.commit}.`;
      if (saved.notice) text += ` ${saved.notice}`;
      text += " Para aplicar el cambio, Up.";
      this.showMessage(saved.notice ? "warn" : "ok", text);
      this.showFile(name);
    } finally {
      this.setSaving(false);
    }
  }

  confirmDiff(f: FileState, diff: string, issues: Issue[]): Promise<boolean> {
    const d = this.diffDialog;
    d.querySelector(".diff-file")!.textContent = f.path.split("/").pop()!;
    // Los avisos no frenan el guardado, pero se ven antes de confirmar.
    this.fillIssues(d.querySelector<HTMLElement>(".diff-warnings")!, issues, false);
    const pre = d.querySelector(".diff")!;
    pre.replaceChildren();
    for (const line of diff.split("\n")) {
      // Los encabezados de git (diff --git, index) no le dicen nada a quien
      // edita; ---/+++ tampoco: el archivo es uno solo.
      if (/^(diff --git|index |--- |\+\+\+ |new file mode)/.test(line)) continue;
      let cls = "";
      if (line.startsWith("@@")) cls = "diff-hunk";
      else if (line.startsWith("+")) cls = "diff-add";
      else if (line.startsWith("-")) cls = "diff-del";
      else if (line.startsWith("\\")) cls = "diff-meta";
      pre.append(el("span", cls, line + "\n"));
    }
    return new Promise((resolve) => {
      const ok = d.querySelector<HTMLButtonElement>("[data-confirm]")!;
      const done = (v: boolean) => { ok.onclick = null; d.onclose = null; d.close(); resolve(v); };
      ok.onclick = () => done(true);
      d.onclose = () => done(false);
      d.showModal();
      ok.focus();
    });
  }

  // Mensajes

  hideMessage(): void { this.msg.hidden = true; }

  showMessage(kind: "ok" | "info" | "warn" | "error", text: string, output?: string): HTMLElement {
    const icons = { ok: "check_circle", info: "info", warn: "warning", error: "error" };
    // Con prefijo: "error" a secas es una clase de color de Beer CSS.
    this.msg.dataset.kind = kind;
    if (!this.nuevo) this.msg.className = "small-round no-elevate compose-msg msg-" + kind;
    const icon = this.msg.querySelector(".msg-icon");
    if (icon) icon.textContent = icons[kind];
    const t = this.msg.querySelector<HTMLElement>(".msg-text")!;
    t.replaceChildren(text);
    const pre = this.msg.querySelector<HTMLElement>(".msg-output")!;
    pre.textContent = output || "";
    pre.hidden = !output;
    this.msg.hidden = false;
    return t;
  }

  showError(res: Partial<AgentErrorBody>, conflict?: boolean): void {
    const t = this.showMessage("error", res.error || "Error desconocido.", res.output);
    if (conflict && /recarg/i.test(res.error || "")) {
      const b = el("button", "btn outlined", "Recargar");
      b.addEventListener("click", () => {
        this.files[this.current].saved = this.text(this.current); // sin el aviso de cambios sin guardar
        for (const n of Object.keys(this.files)) this.files[n].saved = this.text(n);
        location.reload();
      });
      t.append(" ", b);
    }
  }

  // Acciones

  confirmDown(): void {
    const d = this.downDialog;
    const ok = d.querySelector<HTMLButtonElement>("[data-confirm]")!;
    ok.onclick = () => { d.close(); this.runAction("down"); };
    d.showModal();
  }

  setBusy(on: boolean, external?: boolean): void {
    for (const b of this.actionBtns) b.disabled = on;
    this.busyNote.hidden = !external;
  }

  async runAction(action: string): Promise<void> {
    this.setBusy(true);
    const [status, res] = await post<RunStarted>(`${this.base}/actions/${action}`);
    if (status !== 200) {
      this.setBusy(false);
      this.showError(res);
      return;
    }
    this.watchRun(res.run!, action);
  }

  watchRun(url: string, action: string): void {
    this.setBusy(true);
    this.output.hidden = false;
    this.output.querySelector(".run-title")!.textContent = `Salida de ${action}`;
    this.viewer.open(url);
    this.fitHeight();
    this.output.scrollIntoView({ behavior: "smooth", block: "nearest" });
  }

  actionEnded(data: RunEnd | null): [string, string] | null {
    this.setBusy(false);
    if (!data) return null; // se perdió la conexión: el visor ya lo dice
    return data.ok ? ["up", "Terminó bien"] : ["down", "Falló"];
  }
}

