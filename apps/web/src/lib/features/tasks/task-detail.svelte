<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import type { components } from '#lib/api/generated/schema.js';
	import { ApiError } from '#lib/api/errors.js';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import TextAreaField from '#lib/components/feedback/text-area-field.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { formatInstant } from '#lib/shared/format.js';
	import { PagedList } from '#lib/shared/paged.svelte.js';
	import { poll } from '#lib/shared/poll.js';
	import ActionButtons from './action-buttons.svelte';
	import { activityLabel, changeSummary } from './activity.js';
	import Checklist from './checklist.svelte';
	import Comments from './comments.svelte';
	import { deadlineLabel } from './deadline.js';
	import { TaskEditor } from './editor.svelte.js';
	import Files from './files.svelte';
	import ReasonDialog from './reason-dialog.svelte';
	import RequestReviewDialog from './request-review-dialog.svelte';
	import ReviewPanel from './review-panel.svelte';
	import TaskBadges from './task-badges.svelte';
	import TaskDialog from './task-dialog.svelte';
	import { mustReview, TaskRunner, type Task } from './tasks.svelte.js';

	let { id }: { id: string } = $props();
	const session = getSession();
	let editor = $state.raw<TaskEditor | null>(null);
	let status = $state<'loading' | 'ready' | 'missing' | 'failed'>('loading');
	let editing = $state.raw<Task | null>(null);

	const comments = new PagedList<components['schemas']['Comment']>(
		async (cursor) =>
			(
				await session.api.GET('/tasks/{id}/comments', {
					params: { path: { id }, query: { cursor } }
				})
			).data!
	);
	const history = new PagedList<components['schemas']['TaskHistoryEntry']>(
		async (cursor) =>
			(
				await session.api.GET('/tasks/{id}/activity', {
					params: { path: { id }, query: { cursor } }
				})
			).data!
	);

	async function load() {
		try {
			show((await session.api.GET('/tasks/{id}', { params: { path: { id } } })).data!.data);
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			if (error.status === 404) status = 'missing';
			else if (status !== 'ready') status = 'failed';
		}
	}
	function show(task: Task) {
		if (editor) editor.show(task);
		else {
			editor = new TaskEditor(task, (stale) => {
				if (stale) void load();
				void history.refresh();
			});
		}
		status = 'ready';
	}
	const refresh = () => {
		void load();
		void comments.refresh();
		void history.refresh();
	};
	refresh();
	onMount(() => poll(refresh));

	const runner = new TaskRunner(session, (task) => {
		if (task) show(task);
		else void load();
		void history.refresh();
	});
</script>

{#if status === 'loading'}
	<div role="status" aria-label="Memuat tugas" class="grid gap-3">
		<Skeleton class="h-10" /><Skeleton class="h-40" />
	</div>
{:else if status === 'missing'}
	<h1 class="text-2xl font-semibold tracking-tight">Tugas tidak ditemukan</h1>
	<p class="mt-2 text-muted-foreground">Periksa kembali alamat tugas ini.</p>
{:else if status === 'failed' || !editor}
	<LoadError retry={load} />
{:else}
	{@const task = editor.task}
	<article class="grid grid-cols-[minmax(0,1fr)] gap-8">
		<header class="grid gap-3">
			<p class="text-sm text-muted-foreground">TASK-{task.number}</p>
			<h1 class="text-2xl font-semibold tracking-tight wrap-anywhere">{task.title}</h1>
			<p class="flex flex-wrap gap-2"><TaskBadges {task} /></p>
			<div class="flex flex-wrap gap-2">
				<ActionButtons {task} {runner} busy={editor.form.pending || editor.uploading} />
				{#if task.allowed_actions.includes('edit')}
					<Button variant="outline" onclick={() => (editing = task)}>Ubah</Button>
				{/if}
			</div>
			{#if task.requires_review && task.status !== 'done'}
				<p class="text-sm text-muted-foreground">{mustReview}</p>
			{/if}
			{#if task.archived_at}
				<p class="text-sm text-muted-foreground">
					Tugas ini diarsipkan dan hanya dapat dibaca. Pulihkan untuk mengubahnya.
				</p>
			{/if}
		</header>

		<dl class="grid gap-x-6 gap-y-3 rounded-lg border p-4 text-sm sm:grid-cols-[10rem_1fr]">
			<dt class="text-muted-foreground">Penanggung jawab</dt>
			<dd class="wrap-anywhere">
				{task.assignee.display_name}{task.assignee.is_active ? '' : ' (nonaktif)'}
			</dd>
			{#if task.reviewer}
				<dt class="text-muted-foreground">Reviewer</dt>
				<dd class="wrap-anywhere">
					{task.reviewer.display_name}{task.reviewer.is_active ? '' : ' (nonaktif)'}
				</dd>
			{/if}
			<dt class="text-muted-foreground">Dibuat oleh</dt>
			<dd class="wrap-anywhere">
				{task.creator.display_name} · {formatInstant(task.created_at)}
			</dd>
			<dt class="text-muted-foreground">Tenggat</dt>
			<dd>{deadlineLabel(task)}</dd>
			{#if task.event}
				<dt class="text-muted-foreground">Event</dt>
				<dd class="wrap-anywhere">
					<a
						href={resolve('/(app)/events/[id]', { id: task.event.id })}
						class="rounded-sm underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring"
						>{task.event.title}{task.event.is_archived ? ' (diarsipkan)' : ''}</a
					>
				</dd>
			{/if}
			{#if task.completed_at && task.completed_by}
				<dt class="text-muted-foreground">Diselesaikan</dt>
				<dd class="wrap-anywhere">
					{task.completed_by.display_name} · {formatInstant(task.completed_at)} · {task.completion_method ===
					'direct'
						? 'tanpa review'
						: 'disetujui reviewer'}
				</dd>
			{/if}
			<dt class="text-muted-foreground">Deskripsi</dt>
			<dd class="wrap-anywhere whitespace-pre-wrap">{task.description || 'Tidak ada.'}</dd>
		</dl>

		<Files {editor} />
		{#if task.reviews.length}<ReviewPanel reviews={task.reviews} />{/if}
		{#if task.needs_override_reason && task.allowed_actions.includes('edit')}
			<TextAreaField
				label="Alasan mengubah checklist atau file"
				hint="Wajib karena Anda bukan pembuat atau penanggung jawab tugas ini."
				rows={2}
				maxlength={500}
				bind:value={editor.reason}
				error={editor.form.error?.fields.admin_override_reason}
			/>
		{/if}
		<!-- Aksi status mengganti versi; checklist menunggu agar tidak bentrok sendiri. -->
		<fieldset class="contents" disabled={runner.form.pending}><Checklist {editor} /></fieldset>
		<Comments
			taskId={id}
			allowed={task.allowed_actions.includes('comment')}
			list={comments}
			onchanged={() => {
				void comments.refresh();
				void history.refresh();
			}}
		/>

		<section class="grid gap-3" aria-labelledby="judul-riwayat">
			<h2 id="judul-riwayat" class="text-lg font-medium">Riwayat</h2>
			{#if history.status === 'loading'}
				<Skeleton class="h-16" />
			{:else if history.status === 'failed'}
				<LoadError retry={() => history.reload()} />
			{:else}
				<ol class="grid gap-3 text-sm">
					{#each history.items as entry (entry.id)}
						{@const detail = changeSummary(entry.action, entry.after_data ?? entry.before_data)}
						<li class="border-l-2 pl-3 wrap-anywhere">
							<p>
								<span class="font-medium">{entry.actor.display_name}</span>
								{activityLabel[entry.action] ?? entry.action}{detail ? `: ${detail}` : ''}
							</p>
							{#if entry.reason}<p class="whitespace-pre-wrap">
									{entry.action === 'review.request_changes' ? 'Catatan' : 'Alasan'}: {entry.reason}
								</p>{/if}
							<p class="text-muted-foreground">{formatInstant(entry.created_at)}</p>
						</li>
					{/each}
				</ol>
				{#if history.cursor}
					<Button variant="outline" disabled={history.loadingMore} onclick={() => history.more()}
						>{history.loadingMore ? 'Memuat…' : 'Muat riwayat lama'}</Button
					>
				{/if}
			{/if}
		</section>
	</article>
{/if}

{#if editing}
	<TaskDialog
		task={editing}
		onclose={() => (editing = null)}
		onsaved={(task) => {
			editing = null;
			show(task);
			void history.refresh();
		}}
	/>
{/if}
{#if runner.asking?.action === 'request_review'}
	<RequestReviewDialog {runner} task={runner.asking.task} />
{:else if runner.asking}
	<ReasonDialog {runner} {...runner.asking} />
{/if}
