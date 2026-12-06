<script lang="ts">
	import { ToggleGroup as ToggleGroupPrimitive } from "bits-ui";
	import { type ToggleVariants, toggleVariants } from "$lib/components/ui/toggle/index.ts";
	import { cn } from "$lib/utils.ts";
	import { getToggleGroupCtx } from "./toggle-group.svelte";

	let {
		ref = $bindable(null),
		value = $bindable(),
		class: className,
		size,
		variant,
		...restProps
	}: ToggleGroupPrimitive.ItemProps & ToggleVariants = $props();

	const ctx = getToggleGroupCtx();
</script>

<ToggleGroupPrimitive.Item
	bind:ref
	data-slot="toggle-group-item"
	data-size={ctx.size || size}
	data-spacing={ctx.spacing}
	class={cn(
		"shrink-0 focus:z-10 focus-visible:z-10 bg-transparent text-muted-foreground uppercase tracking-rotulo text-rotulo hover:bg-transparent hover:text-foreground aria-pressed:bg-transparent data-[state=on]:bg-transparent data-[state=on]:text-foreground data-[state=on]:font-fuerte data-[state=on]:underline decoration-1 underline-offset-8",
		// Las opciones de un grupo van sueltas, sin recuadro ni divisiones
		// (estilo «Líneas»): la elegida, con la letra encendida y subrayada.
		// Por eso no se le pasa la variante: queda la de base aunque se pida
		// outline.
		toggleVariants({ size: ctx.size || size }),
		className
	)}
	{value}
	{...restProps}
/>
