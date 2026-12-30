<script lang="ts">
	import XIcon from '@lucide/svelte/icons/x';
	import Field from '#lib/components/feedback/field.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import type { TaskEditor } from './editor.svelte.js';

	let { editor }: { editor: TaskEditor } = $props();
	const session = getSession();
	const editable = $derived(editor.task.allowed_actions.includes('edit'));
	let label = $state('');
	let url = $state('');

	async function add(event: SubmitEvent) {
		event.preventDefault();
		const link = { label: label.trim(), url: url.trim() };
		const added = await editor.submit(['link.add', link], (params, body) =>
			session.api.POST('/tasks/{id}/links', { params, body: { ...body, ...link } })
		);
		if (added) label = url = '';
	}

	const remove = (link_id: string) =>
		editor.submit(['link.delete', link_id], ({ path, header }) =>
			session.api.DELETE('/tasks/{id}/links/{link_id}', {
				params: { path: { ...path, link_id }, header: { ...header, ...editor.deleteHeaders() } }
			})
		);
</script>

<section class="grid gap-3" aria-labelledby="judul-link">
	<h2 id="judul-link" class="text-lg font-medium">Link hasil pekerjaan</h2>
	{#if editor.task.links.length}
		<ul class="divide-y rounded-lg border">
			{#each editor.task.links as link (link.id)}
				<li class="flex items-center justify-between gap-2 px-3 py-2">
					<!-- eslint-disable svelte/no-navigation-without-resolve -- situs luar, hanya http/https dari server -->
					<a
						href={link.url}
						target="_blank"
						rel="noopener noreferrer"
						class="min-w-0 rounded-sm text-sm wrap-anywhere underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring"
						>{link.label}<span class="sr-only"> (membuka tab baru)</span></a
					>
					<!-- eslint-enable svelte/no-navigation-without-resolve -->
					{#if editable}
						<Button
							variant="ghost"
							size="icon-sm"
							aria-label="Hapus link {link.label}"
							disabled={editor.form.pending}
							onclick={() => remove(link.id)}><XIcon /></Button
						>
					{/if}
				</li>
			{/each}
		</ul>
	{:else if !editable}
		<p class="text-sm text-muted-foreground">Tidak ada link.</p>
	{/if}
	{#if editable}
		<form class="grid items-end gap-3 sm:grid-cols-[1fr_1fr_auto]" onsubmit={add} novalidate>
			<Field label="Nama link" autocomplete="off" maxlength={160} bind:value={label} />
			<Field
				label="Alamat link"
				type="url"
				autocomplete="off"
				placeholder="https://"
				maxlength={2048}
				bind:value={url}
			/>
			<Button
				type="submit"
				variant="outline"
				disabled={!label.trim() || !url.trim() || editor.form.pending}>Tambah link</Button
			>
		</form>
	{/if}
</section>
