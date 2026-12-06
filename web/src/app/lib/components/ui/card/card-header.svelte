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
	data-slot="card-header"
	class={cn(
		"gap-1 rounded-t-caja px-4 group-data-[size=sm]/card:px-3 [.border-b]:pb-4 group/card-header grid auto-rows-min items-start has-data-[slot=card-action]:grid-cols-accion",
		className
	)}
	{...restProps}
>
	{@render children?.()}
</div>
