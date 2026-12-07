<script lang="ts">
	import { cn, type WithElementRef } from "$lib/utils.ts";
	import { rotuloMenu } from "../menu.ts";
	import type { HTMLAttributes } from "svelte/elements";

	let {
		ref = $bindable(null),
		class: className,
		inset,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> & {
		inset?: boolean;
	} = $props();
</script>

<div
	bind:this={ref}
	data-slot="dropdown-menu-label"
	data-inset={inset}
	class={cn(rotuloMenu, "data-inset:pl-8", className)}
	{...restProps}
>
	{@render children?.()}
</div>
