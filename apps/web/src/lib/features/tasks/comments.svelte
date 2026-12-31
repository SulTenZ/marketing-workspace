<script lang="ts">
	import { toast } from 'svelte-sonner';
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
		onchanged
	}: {
		taskId: string;
		allowed: boolean;
		list: PagedList<components['schemas']['Comment']>;
		onchanged: () => void;
	} = $props();
	type Comment = components['schemas']['Comment'];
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
		onchanged();
	}

	let editing = $state.raw<Comment | null>(null);
	let draft = $state('');
	let editForm = $state.raw(new FormState());

	async function save(event: SubmitEvent) {
		event.preventDefault();
		const { id } = editing!;
		const text = draft.trim();
		const saved = await editForm.submit([id, text], (key) =>
			session.api.PATCH('/tasks/{id}/comments/{comment_id}', {
				params: { path: { id: taskId, comment_id: id }, header: { 'Idempotency-Key': key } },
				body: { body: text }
			})
		);
		if (!saved) return;
		editing = null;
		onchanged();
	}

	const removal = new FormState();
	async function remove(comment: Comment) {
		if (!confirm('Hapus komentar ini? Isinya tidak dapat dikembalikan.')) return;
		const removed = await removal.submit(comment.id, (key) =>
			session.api.DELETE('/tasks/{id}/comments/{comment_id}', {
				params: { path: { id: taskId, comment_id: comment.id }, header: { 'Idempotency-Key': key } }
			})
		);
		if (removal.error) toast.error(removal.error.message);
		if (removed || removal.error?.status === 404) onchanged();
	}
</script>

<section class="grid gap-3" aria-labelledby="judul-komentar">
	<h2 id="judul-komentar" class="text-lg font-medium">Komentar</h2>
	{#if allowed}
		<form class="grid gap-3" onsubmit={add} novalidate>
			<FormError message={form.message} />
			<TextAreaField
				label="Tulis komentar"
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
						<span class="text-muted-foreground"
							>· {formatInstant(comment.created_at)}{comment.edited_at
								? ` · diedit ${formatInstant(comment.edited_at)}`
								: ''}</span
						>
					</p>
					{#if editing?.id === comment.id}
						<form class="mt-2 grid gap-3" onsubmit={save} novalidate>
							<FormError message={editForm.message} />
							<TextAreaField
								label="Ubah komentar"
								maxlength={5000}
								rows={3}
								bind:value={draft}
								error={editForm.error?.fields.body}
							/>
							<div class="flex gap-2">
								<Button type="submit" size="sm" disabled={!draft.trim() || editForm.pending}
									>Simpan komentar</Button
								>
								<Button size="sm" variant="outline" onclick={() => (editing = null)}>Batal</Button>
							</div>
						</form>
					{:else}
						<p class="mt-1 text-sm wrap-anywhere whitespace-pre-wrap">{comment.body}</p>
						{#if comment.can_edit || comment.can_delete}
							<div class="mt-1 -ml-2 flex">
								{#if comment.can_edit}
									<Button
										size="sm"
										variant="ghost"
										aria-label="Ubah komentar {comment.author.display_name}"
										onclick={() => {
											editing = comment;
											draft = comment.body;
											editForm = new FormState();
										}}>Ubah</Button
									>
								{/if}
								{#if comment.can_delete}
									<Button
										size="sm"
										variant="ghost"
										aria-label="Hapus komentar {comment.author.display_name}"
										onclick={() => remove(comment)}>Hapus</Button
									>
								{/if}
							</div>
						{/if}
					{/if}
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
