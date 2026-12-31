<script lang="ts">
	import { toast } from 'svelte-sonner';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import type { PagedList } from '#lib/shared/paged.svelte.js';
	import TaskCard from './task-card.svelte';
	import {
		mustReview,
		statusLabel,
		type Status,
		type TaskRunner,
		type TaskSummary,
		type Transition
	} from './tasks.svelte.js';

	let {
		columns,
		runner
	}: { columns: { status: Status; list: PagedList<TaskSummary> }[]; runner: TaskRunner } = $props();

	let dragged = $state.raw<TaskSummary | null>(null);
	let over = $state<Status | null>(null);

	const moves: Record<string, Transition> = {
		'todo>in_progress': 'start',
		'in_progress>todo': 'return_to_todo',
		'in_progress>done': 'complete',
		'in_progress>review': 'request_review',
		'review>done': 'approve'
	};

	/** Kolom dimuat sendiri-sendiri; kartu lama disembunyikan bila kolom lain memuat versi lebih baru. */
	const moved = (task: TaskSummary) =>
		columns.some(({ list }) =>
			list.items.some(({ id, version }) => id === task.id && version > task.version)
		);

	/** Kartu tidak dipindah sebelum server menyetujui, sehingga penolakan tidak perlu dibatalkan. */
	function drop(target: Status) {
		const task = dragged;
		dragged = over = null;
		if (!task || task.status === target) return;
		const move = `${task.status}>${target}`;
		const can = (each: Transition) => task.allowed_actions.includes(each);
		// Reviewer mengembalikan tugas dengan catatan; yang lain menarik kembali permintaannya.
		const action =
			move === 'review>in_progress'
				? can('request_changes')
					? 'request_changes'
					: 'cancel_review'
				: moves[move];
		if (!action) {
			toast.error(
				task.status === 'done'
					? 'Tugas yang sudah selesai tidak dapat dipindahkan.'
					: task.status === 'review'
						? 'Batalkan review dahulu sebelum mengembalikan tugas.'
						: 'Mulai tugas dahulu sebelum memindahkannya ke sini.'
			);
		} else if (!can(action)) {
			toast.error(
				action === 'complete' && can('request_review')
					? mustReview
					: action === 'approve'
						? 'Hanya reviewer yang dapat menyetujui tugas ini.'
						: 'Hanya penanggung jawab yang dapat memindahkan tugas ini.'
			);
		} else void runner.begin(task, action);
	}
</script>

<div class="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
	{#each columns as { status, list } (status)}
		<section
			aria-label={statusLabel[status]}
			class="grid content-start gap-3 rounded-lg border bg-muted/40 p-3 {over === status
				? 'ring-3 ring-ring'
				: ''}"
			ondragover={(event) => {
				if (!dragged) return;
				event.preventDefault();
				over = status;
			}}
			ondragleave={(event) => {
				if (!event.currentTarget.contains(event.relatedTarget as Node | null)) over = null;
			}}
			ondrop={(event) => {
				event.preventDefault();
				drop(status);
			}}
		>
			<h2 class="px-1 text-sm font-medium">{statusLabel[status]}</h2>
			{#if list.status === 'loading'}
				<Skeleton class="h-24" />
			{:else if list.status === 'failed'}
				<LoadError retry={() => list.reload()} />
			{:else}
				<ul class="grid gap-3">
					{#each list.items.filter((task) => !moved(task)) as task (task.id)}
						<li
							class="cursor-grab rounded-md border bg-background p-3 shadow-xs active:cursor-grabbing"
							draggable="true"
							ondragstart={(event) => {
								event.dataTransfer?.setData('text/plain', task.id);
								dragged = task;
							}}
							ondragend={() => (dragged = over = null)}
						>
							<TaskCard {task} {runner} status={false} />
						</li>
					{:else}
						<li class="p-4 text-center text-sm text-muted-foreground">Tidak ada tugas.</li>
					{/each}
				</ul>
				{#if list.cursor}
					<Button variant="outline" disabled={list.loadingMore} onclick={() => list.more()}>
						{list.loadingMore ? 'Memuat…' : 'Muat lagi'}
					</Button>
				{/if}
			{/if}
		</section>
	{/each}
</div>
