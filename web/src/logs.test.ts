// Tests de la lógica pura del visor. Los corre go test (TestNode en
// web/node_test.go) si hay Node.
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLang } from "./app/lib/i18n.ts";

setLang("es"); // los tests comprueban los textos en castellano
import { detectLevel, stripAnsi, INFO, WARN, ERROR } from "./level.ts";
import { LogBuffer } from "./buffer.ts";

test("detectLevel", () => {
  const cases = [
    ["ERROR: relation does not exist", ERROR],
    ["2026/11/10 FATAL boom", ERROR],
    ['time=x level=ERROR msg="falló"', ERROR],
    ["t=x lvl=eror msg=x", ERROR],
    ['{"level":"error","msg":"x"}', ERROR],
    ['{"severity": "ERROR"}', ERROR],
    ["[error] 12#12: connect() failed", ERROR],
    ['{"level":50,"msg":"x"}', ERROR],
    ["WARN deprecated", WARN],
    ['{"level":"warn"}', WARN],
    ["level=warning msg=x", WARN],
    ['{"level":40}', WARN],
    ["0 errors, 2 warnings", INFO],
    ["error handling refactor", INFO],
    ['{"level":"info","msg":"error count 0"}', INFO],
    ['{"level":30}', INFO],
    ["ERRORS=0", INFO],
    ["", INFO],
  ] as const;
  for (const [s, want] of cases) assert.equal(detectLevel(s), want, s);
});

test("stripAnsi", () => {
  assert.equal(stripAnsi("\x1b[32mINFO\x1b[0m listo"), "INFO listo");
  assert.equal(stripAnsi("\x1b[?25lnada"), "nada");
  assert.equal(stripAnsi("sin escapes"), "sin escapes");
});

interface Row {
  text: string;
  even: boolean;
  seq?: number;
}

const mk = (n: number) => Array.from({ length: n }, (_, i) => ({ text: `l${i}`, even: i % 2 === 0 }));

test("buffer sin filtro descarta las viejas de a tandas", () => {
  const b = new LogBuffer<Row>(100);
  assert.equal(b.push(mk(112)), 0); // dentro del margen de 1/8
  assert.equal(b.size, 112);
  const dropped = b.push(mk(1));
  assert.equal(dropped, 13);
  assert.equal(b.size, 100);
  assert.equal(b.at(0).seq, 13);
  assert.equal(b.at(99).seq, 112);
});

test("buffer con filtro", () => {
  const b = new LogBuffer<Row>(100);
  b.push(mk(10));
  b.setFilter((l) => l.even);
  assert.equal(b.size, 5);
  assert.equal(b.at(1).text, "l2");
  b.push(mk(2)); // l0 (par) y l1
  assert.equal(b.size, 6);
  assert.equal(b.at(5).seq, 10);

  // Al descartar, la vista pierde solo las filas filtradas que se fueron.
  const dropped = b.push(mk(101));
  assert.equal(b.lines.length, 100);
  assert.equal(b.at(0).seq! >= b.base, true);
  assert.equal(dropped, 7); // las pares de las 13 descartadas: seq 0,2,…,12
  b.setFilter(null);
  assert.equal(b.size, 100);
});

test("buffer por hora: lo que llega tarde va a su lugar", () => {
  interface T {
    t: number;
    text: string;
    seq?: number;
  }
  const b = new LogBuffer<T>(100, (x, y) => x.t < y.t);
  const at = (t: number, text = `l${t}`) => ({ t, text });
  b.push([at(1), at(2), at(14, "Degradado")]); // el estado llega antes que las líneas del arranque
  b.push([at(3), at(5)]);
  b.push([at(15)]);
  assert.deepEqual(b.lines.map((l) => l.text), ["l1", "l2", "l3", "l5", "Degradado", "l15"]);
  assert.deepEqual(b.lines.map((l) => l.seq), [0, 1, 2, 3, 4, 5]);
  // Con la misma hora, la que llegó primero queda primero.
  b.push([at(5, "otra a las 5")]);
  assert.equal(b.lines[4].text, "otra a las 5");
  // Con filtro, la vista también queda en orden.
  b.setFilter((l) => l.t % 2 === 1);
  b.push([at(4), at(7)]);
  assert.deepEqual(Array.from({ length: b.size }, (_, i) => b.at(i).text), ["l1", "l3", "l5", "otra a las 5", "l7", "l15"]);
});
