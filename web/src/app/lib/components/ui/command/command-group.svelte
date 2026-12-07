<script lang="ts">
	import { Command as CommandPrimitive } from "bits-ui";
	import { cn } from "$lib/utils.ts";
	import { rotuloMenu } from "../menu.ts";

	let { ref = $bindable(null), class: className, children, heading, ...restProps }: CommandPrimitive.GroupProps & { heading?: string } = $props();
</script>

<CommandPrimitive.Group bind:ref data-slot="command-group" class={cn("overflow-hidden", className)} {...restProps}>
	{#if heading}
		<CommandPrimitive.GroupHeading class={rotuloMenu}>{heading}</CommandPrimitive.GroupHeading>
	{/if}
	<CommandPrimitive.GroupItems {children} />
</CommandPrimitive.Group>
