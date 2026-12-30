<script lang="ts">
	import { Label } from '#lib/components/ui/label/index.js';
	import { NativeSelect, NativeSelectOption } from '#lib/components/ui/native-select/index.js';

	let {
		label,
		options,
		hint,
		error,
		value = $bindable()
	}: {
		label: string;
		options: { value: string; label: string }[];
		hint?: string;
		error?: string;
		value: string;
	} = $props();
	const id = $props.id();
</script>

<div class="grid gap-2">
	<Label for={id}>{label}</Label>
	<NativeSelect
		{id}
		bind:value
		class="w-full"
		aria-invalid={error ? true : undefined}
		aria-describedby={error || hint ? `${id}-note` : undefined}
	>
		{#each options as option (option.value)}
			<NativeSelectOption value={option.value}>{option.label}</NativeSelectOption>
		{/each}
	</NativeSelect>
	{#if error || hint}
		<p id="{id}-note" class="text-sm {error ? 'text-destructive' : 'text-muted-foreground'}">
			{error ?? hint}
		</p>
	{/if}
</div>
