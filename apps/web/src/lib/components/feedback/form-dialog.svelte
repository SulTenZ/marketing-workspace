<script lang="ts">
	import type { Snippet } from 'svelte';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import type { FormState } from '#lib/shared/form.svelte.js';
	import FormError from './form-error.svelte';

	let {
		title,
		description,
		submitLabel,
		form,
		dirty,
		onsubmit,
		onclose,
		children
	}: {
		title: string;
		description: string;
		submitLabel: string;
		form: FormState;
		dirty: boolean;
		onsubmit: () => void;
		onclose: () => void;
		children: Snippet;
	} = $props();

	function setOpen(open: boolean) {
		if (open || form.pending) return;
		if (dirty && !confirm('Isian belum disimpan. Tutup dan buang perubahan?')) return;
		onclose();
	}
</script>

<Dialog.Root bind:open={() => true, setOpen}>
	<Dialog.Content class="max-h-[calc(100dvh-2rem)] overflow-y-auto">
		<Dialog.Header>
			<Dialog.Title>{title}</Dialog.Title>
			<Dialog.Description>{description}</Dialog.Description>
		</Dialog.Header>
		<form
			class="grid gap-4"
			novalidate
			onsubmit={(event) => {
				event.preventDefault();
				onsubmit();
			}}
		>
			<FormError message={form.message} />
			{@render children()}
			<Dialog.Footer>
				<Button variant="outline" onclick={() => setOpen(false)} disabled={form.pending}
					>Batal</Button
				>
				<Button type="submit" disabled={form.pending}>
					{form.pending ? 'Menyimpan…' : submitLabel}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
