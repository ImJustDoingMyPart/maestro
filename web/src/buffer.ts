// Buffer de las últimas N líneas y la vista filtrada sobre él.
//
// Cada línea lleva un número de secuencia que no se repite. El buffer
// guarda las líneas en un array y, cuando se pasa de la capacidad, descarta
// las más viejas de a tandas (splice de a una sería O(n) por línea). La
// vista filtrada es la lista de secuencias que pasan el filtro.
//
// Con before, una línea que llega más vieja que la última se inserta en su
// lugar en vez de ir al final: un cambio de estado que el monitor vio
// tarde, o las líneas del arranque de un contenedor que llegan después
// del cambio de estado que lo anunció. Casi siempre llegan en orden, y
// cuando no, el lugar está cerca del final.

// Lo único que el buffer le pide a una línea es dónde anotar su secuencia.
export interface Sequenced {
  seq?: number;
}

export class LogBuffer<T extends Sequenced> {
  declare cap: number;
  declare lines: T[];
  declare base: number;
  declare filter: ((l: T) => boolean) | null;
  declare idx: number[];
  declare before: ((a: T, b: T) => boolean) | null;

  constructor(cap: number, before: ((a: T, b: T) => boolean) | null = null) {
    this.cap = cap;
    this.before = before;
    this.lines = [];
    this.base = 0; // secuencia de lines[0]
    this.filter = null; // función línea → bool, o null para "todas"
    this.idx = []; // secuencias que pasan el filtro (solo si hay filtro)
  }

  get size(): number {
    return this.filter ? this.idx.length : this.lines.length;
  }

  // at devuelve la i-ésima línea de la vista.
  at(i: number): T {
    return this.filter ? this.lines[this.idx[i] - this.base] : this.lines[i];
  }

  // push agrega líneas y devuelve cuántas filas de la vista se fueron por
  // arriba al descartar las viejas: el visor corre el scroll esa cantidad
  // para que lo que se está leyendo no salte.
  push(batch: T[]): number {
    for (const l of batch) {
      const n = this.lines.length;
      if (this.before && n > 0 && this.before(l, this.lines[n - 1])) {
        this.insert(l);
        continue;
      }
      l.seq = this.base + n;
      this.lines.push(l);
      if (this.filter && this.filter(l)) this.idx.push(l.seq);
    }
    const slack = Math.max(1, this.cap >> 3);
    if (this.lines.length <= this.cap + slack) return 0;

    const drop = this.lines.length - this.cap;
    this.lines.splice(0, drop);
    this.base += drop;
    if (!this.filter) return drop;
    let k = 0;
    while (k < this.idx.length && this.idx[k] < this.base) k++;
    this.idx.splice(0, k);
    return k;
  }

  // insert pone l antes de las que van después de ella, buscando desde el
  // final, y renumera las de atrás (y su parte de la vista filtrada).
  insert(l: T): void {
    let i = this.lines.length - 1;
    while (i > 0 && this.before!(l, this.lines[i - 1])) i--;
    this.lines.splice(i, 0, l);
    for (let k = i; k < this.lines.length; k++) this.lines[k].seq = this.base + k;
    if (this.filter) {
      const from = this.base + i;
      while (this.idx.length && this.idx[this.idx.length - 1] >= from) this.idx.pop();
      for (let k = i; k < this.lines.length; k++) if (this.filter(this.lines[k])) this.idx.push(this.lines[k].seq!);
    }
  }

  setFilter(fn: ((l: T) => boolean) | null): void {
    this.filter = fn;
    this.idx = fn ? this.lines.filter(fn).map((l) => l.seq!) : [];
  }

  clear(): void {
    this.lines = [];
    this.idx = [];
    this.base = 0;
  }
}
