<script lang="ts">
	import type { components } from '#lib/api/generated/schema.js';
	import FormError from '#lib/components/feedback/form-error.svelte';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import TextAreaField from '#lib/components/feedback/text-area-field.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { FormState } from '#lib/shared/form.svelte.js';
	import { formatInstant } from '#lib/shared/format.js';
	import type { PagedList } from '#lib/shared/paged.svelte.js';

	let {
		taskId,
		allowed,
		list,
		onadded
	}: {
		taskId: string;
		allowed: boolean;
		list: PagedList<components['schemas']['Comment']>;
		onadded: () => void;
	} = $props();
	const session = getSession();
	const form = new FormState();
	let body = $state('');

	async function add(event: SubmitEvent) {
		event.preventDefault();
		const text = body.trim();
		const added = await form.submit(text, (key) =>
			session.api.POST('/tasks/{id}/comments', {
				params: { path: { id: taskId }, header: { 'Idempotency-Key': key } },
				body: { body: text }
			})
		);
		if (!added) return;
		body = '';
		onadded();
	}
</script>

<section class="grid gap-3" aria-labelledby="judul-komentar">
	<h2 id="judul-komentar" class="text-lg font-medium">Komentar</h2>
	{#if allowed}
		<form class="grid gap-3" onsubmit={add} novalidate>
			<FormError message={form.message} />
			<TextAreaField
				label="Tulis komentar"
				hint="Komentar tidak dapat diubah atau dihapus."
				maxlength={5000}
				rows={3}
				bind:value={body}
				error={form.error?.fields.body}
			/>
			<Button type="submit" class="justify-self-start" disabled={!body.trim() || form.pending}
				>{form.pending ? 'Mengirim…' : 'Kirim komentar'}</Button
			>
		</form>
	{/if}
	{#if list.status === 'loading'}
		<Skeleton class="h-16" />
	{:else if list.status === 'failed'}
		<LoadError retry={() => list.reload()} />
	{:else if list.items.length === 0}
		<p class="text-sm text-muted-foreground">Belum ada komentar.</p>
	{:else}
		<ul class="grid gap-3">
			{#each list.items as comment (comment.id)}
				<li class="rounded-lg border p-3">
					<p class="text-sm">
						<span class="font-medium">{comment.author.display_name}</span>
						<span class="text-muted-foreground">· {formatInstant(comment.created_at)}</span>
					</p>
					<p class="mt-1 text-sm wrap-anywhere whitespace-pre-wrap">{comment.body}</p>
				</li>
			{/each}
		</ul>
		{#if list.cursor}
			<Button variant="outline" disabled={list.loadingMore} onclick={() => list.more()}
				>{list.loadingMore ? 'Memuat…' : 'Muat komentar lama'}</Button
			>
		{/if}
	{/if}
</section>
