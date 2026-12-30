<script lang="ts">
	import ArrowDownIcon from '@lucide/svelte/icons/arrow-down';
	import ArrowUpIcon from '@lucide/svelte/icons/arrow-up';
	import XIcon from '@lucide/svelte/icons/x';
	import Field from '#lib/components/feedback/field.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import type { TaskEditor } from './editor.svelte.js';

	let { editor }: { editor: TaskEditor } = $props();
	const session = getSession();
	const task = $derived(editor.task);
	const editable = $derived(task.allowed_actions.includes('edit'));
	let label = $state('');

	async function add(event: SubmitEvent) {
		event.preventDefault();
		const text = label.trim();
		const added = await editor.submit(['checklist.add', text], (params, body) =>
			session.api.POST('/tasks/{id}/checklist', { params, body: { ...body, label: text } })
		);
		if (added) label = '';
	}

	const toggle = (item_id: string, is_checked: boolean) =>
		editor.submit(['checklist.toggle', item_id, is_checked], ({ path, header }, body) =>
			session.api.PATCH('/tasks/{id}/checklist/{item_id}', {
				params: { path: { ...path, item_id }, header },
				body: { ...body, is_checked }
			})
		);

	const remove = (item_id: string) =>
		editor.submit(['checklist.delete', item_id], ({ path, header }) =>
			session.api.DELETE('/tasks/{id}/checklist/{item_id}', {
				params: { path: { ...path, item_id }, header: { ...header, ...editor.deleteHeaders() } }
			})
		);

	function move(index: number, step: 1 | -1) {
		const ordered_ids = task.checklist_items.map(({ id }) => id);
		[ordered_ids[index], ordered_ids[index + step]] = [
			ordered_ids[index + step],
			ordered_ids[index]
		];
		void editor.submit(['checklist.order', ordered_ids], (params, body) =>
			session.api.PUT('/tasks/{id}/checklist/order', { params, body: { ...body, ordered_ids } })
		);
	}
</script>

<section class="grid gap-3" aria-labelledby="judul-checklist">
	<h2 id="judul-checklist" class="text-lg font-medium">
		Checklist
		{#if task.checklist.total}
			<span class="text-sm font-normal text-muted-foreground"
				>{task.checklist.done} dari {task.checklist.total} selesai</span
			>
		{/if}
	</h2>
	{#if task.checklist_items.length}
		<ul class="divide-y rounded-lg border">
			{#each task.checklist_items as item, index (item.id)}
				<li class="flex items-center gap-2 px-3 py-1.5">
					<label class="flex min-h-9 min-w-0 flex-1 items-center gap-3 text-sm wrap-anywhere">
						<input
							type="checkbox"
							class="size-4 shrink-0 accent-primary"
							disabled={!editable}
							checked={item.is_checked}
							onchange={async ({ currentTarget: box }) => {
								if (!(await toggle(item.id, box.checked))) box.checked = item.is_checked;
							}}
						/>
						<span class="min-w-0">{item.label}</span>
					</label>
					{#if editable}
						<Button
							variant="ghost"
							size="icon-sm"
							aria-label="Naikkan {item.label}"
							disabled={index === 0}
							onclick={() => move(index, -1)}><ArrowUpIcon /></Button
						>
						<Button
							variant="ghost"
							size="icon-sm"
							aria-label="Turunkan {item.label}"
							disabled={index === task.checklist_items.length - 1}
							onclick={() => move(index, 1)}><ArrowDownIcon /></Button
						>
						<Button
							variant="ghost"
							size="icon-sm"
							aria-label="Hapus {item.label}"
							disabled={editor.form.pending}
							onclick={() => remove(item.id)}><XIcon /></Button
						>
					{/if}
				</li>
			{/each}
		</ul>
	{:else if !editable}
		<p class="text-sm text-muted-foreground">Tidak ada checklist.</p>
	{/if}
	{#if editable}
		<form class="flex items-end gap-2" onsubmit={add}>
			<div class="min-w-0 flex-1">
				<Field label="Item baru" autocomplete="off" maxlength={500} bind:value={label} />
			</div>
			<Button type="submit" variant="outline" disabled={!label.trim() || editor.form.pending}
				>Tambah item</Button
			>
		</form>
	{/if}
</section>
