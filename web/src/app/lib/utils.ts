// Unión de clases para los componentes (los de shadcn-svelte en
// components/ui y los propios).
//
// cn junta clases y resuelve los choques (si llegan p-2 y p-4, queda la
// última) y tv arma las variantes de un componente. Los dos tienen que
// saber cuáles son los tokens de app.css: sin eso, text-rotulo parecería
// un color y se comería a text-foreground, o rounded-caja no chocaría con
// rounded-control. Por eso usan la misma configuración, y los componentes
// importan tv de acá y no de tailwind-variants.
import { createCn } from "cn/config";
import { createTV } from "tailwind-variants";

const merge = {
	extend: {
		theme: {
			text: ["rotulo", "chico", "cuerpo", "titulo", "pagina", "cifra"],
			radius: ["caja", "control", "flotante", "insignia", "full"],
			font: ["interfaz", "prosa"],
			"font-weight": ["normal", "medio", "fuerte"],
			tracking: ["rotulo"],
			color: [
				"background",
				"foreground",
				"card",
				"popover",
				"primary",
				"primary-foreground",
				"muted",
				"muted-foreground",
				"destructive",
				"border",
				"input",
				"ring",
				"velo",
				"bien",
				"aviso",
				"mal",
				"quieto",
				"serie-1",
				"serie-2",
				"serie-3",
				"serie-4",
				"serie-5",
				"serie-6",
				"serie-7",
				"serie-8",
				"transparent",
				"current",
			],
		},
	},
};

export const cn = createCn(merge);
export const tv = createTV({ twMergeConfig: merge });

export type { VariantProps } from "tailwind-variants";

// Tipos de ayuda de shadcn-svelte para los props de los componentes.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type WithoutChild<T> = T extends { child?: any } ? Omit<T, "child"> : T;
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type WithoutChildren<T> = T extends { children?: any } ? Omit<T, "children"> : T;
export type WithoutChildrenOrChild<T> = WithoutChildren<WithoutChild<T>>;
export type WithElementRef<T, U extends HTMLElement = HTMLElement> = T & { ref?: U | null };
