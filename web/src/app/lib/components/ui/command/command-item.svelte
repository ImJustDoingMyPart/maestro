<script lang="ts">
	import { Command as CommandPrimitive } from "bits-ui";
	import { cn } from "$lib/utils.ts";
	import { filaMenu } from "../menu.ts";

	let { ref = $bindable(null), class: className, ...restProps }: CommandPrimitive.ItemProps = $props();
</script>

<CommandPrimitive.Item
	bind:ref
	data-slot="command-item"
	class={cn(filaMenu, "data-selected:bg-muted data-selected:text-foreground", className)}
	{...restProps}
/>
