<script lang="ts">
	import { Command as CommandPrimitive } from "bits-ui";
	import { cn } from "$lib/utils.ts";

	let { ref = $bindable(null), value = $bindable(""), class: className, ...restProps }: CommandPrimitive.RootProps = $props();
</script>

<CommandPrimitive.Root
	bind:ref
	bind:value
	data-slot="command"
	class={cn("bg-popover text-foreground flex h-full w-full flex-col overflow-hidden", className)}
	{...restProps}
/>
