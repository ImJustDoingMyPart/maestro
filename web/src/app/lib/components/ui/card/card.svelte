<script lang="ts">
	import { cn, type WithElementRef } from "$lib/utils.ts";
	import type { HTMLAttributes } from "svelte/elements";

	let {
		ref = $bindable(null),
		class: className,
		children,
		size = "default",
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> & { size?: "default" | "sm" } = $props();
</script>

<div
	bind:this={ref}
	data-slot="card"
	data-size={size}
	class={cn("ring-border bg-card text-foreground gap-4 overflow-hidden rounded-caja py-4 text-cuerpo ring-1 data-[size=sm]:gap-3 data-[size=sm]:py-3 group/card flex flex-col", className)}
	{...restProps}
>
	{@render children?.()}
</div>
