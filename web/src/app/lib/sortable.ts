// Arrastrar para ordenar, con SortableJS (anda con el dedo), como un
// attachment de Svelte: {@attach sortable(editing && { ... })}.
//
// SortableJS mueve el elemento en la página; al soltarlo se lo devuelve a
// su lugar y se avisa con onmove, que cambia el estado: el estado es lo que
// manda, y así Svelte no pierde la cuenta de sus elementos. Con opciones en
// false no se arma nada; cuando cambian (al entrar o salir del modo
// edición), Svelte desarma el anterior y arma uno nuevo.
import Sortable, { type Options, type SortableEvent } from "sortablejs";
import type { Attachment } from "svelte/attachments";
import { dur } from "./motion.ts";

export interface SortOptions {
  // Qué se arrastra y desde dónde, como en SortableJS.
  draggable: string;
  handle?: string;
  filter?: string;
  // group deja pasar elementos entre listas con el mismo nombre.
  group?: string;
  // ondrag avisa al empezar (true) y al terminar (false) de arrastrar: las
  // páginas no refrescan mientras tanto.
  ondrag?: (on: boolean) => void;
  // onmove llega solo si el elemento cambió de lugar.
  onmove: (e: SortableEvent) => void;
}

export function sortable(opts: SortOptions | false | null | undefined): Attachment<HTMLElement> {
  return (el) => {
    if (!opts) return;
    const { ondrag, onmove, ...rest } = opts;
    let next: Node | null = null;
    const o: Options = {
      ...rest,
      animation: dur("--dur-m"),
      easing: getComputedStyle(document.documentElement).getPropertyValue("--ease").trim(),
      delay: 250,
      delayOnTouchOnly: true,
      forceFallback: true,
      fallbackTolerance: 4,
      preventOnFilter: false,
      ghostClass: "drag-ghost",
      chosenClass: "drag-chosen",
      onStart: (e) => {
        ondrag?.(true);
        next = e.item.nextSibling;
      },
      onEnd: (e) => {
        e.from.insertBefore(e.item, next); // la página vuelve a como la dejó Svelte
        ondrag?.(false);
        if (e.from !== e.to || e.oldDraggableIndex !== e.newDraggableIndex) onmove(e);
      },
    };
    const s = Sortable.create(el, o);
    return () => s.destroy();
  };
}
