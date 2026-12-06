<script lang="ts">
	import { cn, type WithElementRef } from "$lib/utils.ts";
	import type { HTMLAttributes } from "svelte/elements";

	let {
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> = $props();
</script>

<div
	bind:this={ref}
	data-slot="card-title"
	class={cn("text-titulo font-medio group-data-[size=sm]/card:text-cuerpo", className)}
	{...restProps}
>
	{@render children?.()}
</div>
