<script lang="ts">
	import { Command as CommandPrimitive } from "bits-ui";
	import SearchIcon from "@lucide/svelte/icons/search";
	import { cn } from "$lib/utils.ts";

	let { ref = $bindable(null), value = $bindable(""), class: className, ...restProps }: CommandPrimitive.InputProps = $props();
</script>

<div data-slot="command-input-wrapper" class="flex items-center gap-2 border-b px-3 [&_svg]:size-4 [&_svg]:shrink-0">
	<SearchIcon class="text-muted-foreground" />
	<CommandPrimitive.Input
		bind:ref
		bind:value
		data-slot="command-input"
		class={cn("placeholder:text-muted-foreground flex h-10 w-full bg-transparent py-3 text-cuerpo outline-hidden disabled:cursor-not-allowed disabled:opacity-50", className)}
		{...restProps}
	/>
</div>
