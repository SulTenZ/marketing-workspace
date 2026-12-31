<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { resolve } from '$app/paths';
	import type { components } from '#lib/api/generated/schema.js';
	import { ApiError } from '#lib/api/errors.js';
	import FormDialog from '#lib/components/feedback/form-dialog.svelte';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import TextAreaField from '#lib/components/feedback/text-area-field.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { deadlineLabel } from '#lib/features/tasks/deadline.js';
	import TaskBadges from '#lib/features/tasks/task-badges.svelte';
	import TaskDialog from '#lib/features/tasks/task-dialog.svelte';
	import type { TaskSummary } from '#lib/features/tasks/tasks.svelte.js';
	import { FormState } from '#lib/shared/form.svelte.js';
	import { formatInstant } from '#lib/shared/format.js';
	import { PagedList } from '#lib/shared/paged.svelte.js';
	import { poll } from '#lib/shared/poll.js';
	import EventDialog from './event-dialog.svelte';
	import { categoryLabel, scaleLabel, type Event } from './events.js';
	import { scheduleLabel } from './schedule.js';

	let { id }: { id: string } = $props();
	const session = getSession();
	let event = $state.raw<Event | null>(null);
	let status = $state<'loading' | 'ready' | 'missing' | 'failed'>('loading');
	let dialog = $state<'edit' | 'task' | 'archive' | 'restore' | null>(null);
	let form = $state.raw(new FormState());
	let reason = $state('');

	const tasks = new PagedList<TaskSummary>(
		async (cursor) =>
			(await session.api.GET('/events/{id}/tasks', { params: { path: { id }, query: { cursor } } }))
				.data!
	);
	const history = new PagedList<components['schemas']['EventHistoryEntry']>(
		async (cursor) =>
			(
				await session.api.GET('/events/{id}/activity', {
					params: { path: { id }, query: { cursor } }
				})
			).data!
	);
	const activityLabel: Record<string, string> = {
		'event.create': 'membuat event',
		'event.update': 'mengubah event',
		'event.archive': 'mengarsipkan event',
		'event.restore': 'memulihkan event'
	};
	const fieldLabel: Record<string, string> = {
		title: 'judul',
		description: 'deskripsi',
		category: 'kategori',
		scale: 'skala',
		pic_id: 'penanggung jawab',
		location: 'lokasi',
		is_all_day: 'jadwal',
		start_date: 'jadwal',
		end_date: 'jadwal',
		starts_at: 'jadwal',
		ends_at: 'jadwal'
	};
	const changed = (after: Record<string, unknown> | null) =>
		[...new Set(Object.keys(after ?? {}).flatMap((name) => fieldLabel[name] ?? []))].join(', ');

	/** Respons polling yang lebih lama daripada hasil mutasi terakhir diabaikan. */
	function show(next: Event) {
		if (!event || next.version >= event.version) event = next;
		status = 'ready';
	}
	async function load() {
		try {
			show((await session.api.GET('/events/{id}', { params: { path: { id } } })).data!.data);
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			if (error.status === 404) status = 'missing';
			else if (status !== 'ready') status = 'failed';
		}
	}
	const refresh = () => {
		void load();
		void tasks.refresh();
		void history.refresh();
	};
	refresh();
	onMount(() => poll(refresh));

	function ask(action: 'archive' | 'restore') {
		form = new FormState();
		reason = '';
		dialog = action;
	}
	async function transition(action: 'archive' | 'restore') {
		const { version } = event!;
		const saved = await form.submit([action, version, reason], async (key) => {
			const { data } = await session.api.POST(`/events/{id}/${action}` as '/events/{id}/archive', {
				params: { path: { id }, header: { 'Idempotency-Key': key } },
				body: { expected_version: version, reason: reason.trim() }
			});
			show(data!.data);
		});
		if (saved) {
			dialog = null;
			toast.success(action === 'archive' ? 'Event diarsipkan.' : 'Event dipulihkan.');
			void history.refresh();
		} else if (form.error?.status === 409) void load();
	}
</script>

{#if status === 'loading'}
	<div role="status" aria-label="Memuat event" class="grid gap-3">
		<Skeleton class="h-10" /><Skeleton class="h-40" />
	</div>
{:else if status === 'missing'}
	<h1 class="text-2xl font-semibold tracking-tight">Event tidak ditemukan</h1>
	<p class="mt-2 text-muted-foreground">Periksa kembali alamat event ini.</p>
{:else if status === 'failed' || !event}
	<LoadError retry={load} />
{:else}
	{@const { done, total } = event.progress}
	<article class="grid grid-cols-[minmax(0,1fr)] gap-8">
		<header class="grid gap-3">
			<h1 class="text-2xl font-semibold tracking-tight wrap-anywhere">{event.title}</h1>
			<p class="flex flex-wrap gap-2">
				<Badge variant="secondary">{categoryLabel[event.category]}</Badge>
				<Badge variant="outline">{scaleLabel[event.scale]}</Badge>
				{#if event.archived_at}<Badge variant="outline">Arsip</Badge>{/if}
			</p>
			<div class="flex flex-wrap gap-2 empty:hidden">
				{#if event.allowed_actions.includes('edit')}
					<Button variant="outline" onclick={() => (dialog = 'edit')}>Ubah</Button>
				{/if}
				{#if event.allowed_actions.includes('archive')}
					<Button variant="outline" onclick={() => ask('archive')}>Arsipkan</Button>
				{/if}
				{#if event.allowed_actions.includes('restore')}
					<Button onclick={() => ask('restore')}>Pulihkan</Button>
				{/if}
			</div>
			{#if event.archived_at}
				<p class="text-sm text-muted-foreground">
					Event ini diarsipkan dan tidak tampil di kalender. Tugas terkait tetap berjalan.
				</p>
			{/if}
		</header>

		<dl class="grid gap-x-6 gap-y-3 rounded-lg border p-4 text-sm sm:grid-cols-[10rem_1fr]">
			<dt class="text-muted-foreground">Jadwal</dt>
			<dd>{scheduleLabel(event)}</dd>
			<dt class="text-muted-foreground">Lokasi</dt>
			<dd class="wrap-anywhere">{event.location || 'Belum diisi.'}</dd>
			<dt class="text-muted-foreground">Penanggung jawab</dt>
			<dd class="wrap-anywhere">
				{event.pic.display_name}{event.pic.is_active ? '' : ' (nonaktif)'}
			</dd>
			<dt class="text-muted-foreground">Dibuat oleh</dt>
			<dd class="wrap-anywhere">
				{event.creator.display_name} · {formatInstant(event.created_at)}
			</dd>
			<dt class="text-muted-foreground">Deskripsi</dt>
			<dd class="wrap-anywhere whitespace-pre-wrap">{event.description || 'Tidak ada.'}</dd>
		</dl>

		<section class="grid gap-3" aria-labelledby="judul-tugas">
			<div class="flex flex-wrap items-center justify-between gap-3">
				<h2 id="judul-tugas" class="text-lg font-medium">Tugas terkait</h2>
				{#if !event.archived_at}
					<Button variant="outline" onclick={() => (dialog = 'task')}>Tambah tugas</Button>
				{/if}
			</div>
			{#if total}
				<div class="grid gap-2 text-sm">
					<p>{done} dari {total} tugas selesai</p>
					<progress
						value={done}
						max={total}
						aria-label="Progres tugas"
						class="h-2 w-full accent-primary"
					></progress>
				</div>
			{:else}
				<p class="text-sm text-muted-foreground">Belum ada tugas</p>
			{/if}
			{#if tasks.status === 'failed'}
				<LoadError retry={() => tasks.reload()} />
			{:else if tasks.items.length}
				<ul class="divide-y rounded-lg border">
					{#each tasks.items as task (task.id)}
						<li class="grid gap-1.5 p-4">
							<a
								href={resolve('/(app)/tasks/[id]', { id: task.id })}
								class="w-fit rounded-sm font-medium wrap-anywhere underline-offset-4 outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring"
								>TASK-{task.number} {task.title}</a
							>
							<p class="flex flex-wrap gap-2"><TaskBadges {task} /></p>
							<p class="text-sm wrap-anywhere text-muted-foreground">
								{task.assignee.display_name} · {deadlineLabel(task)}
							</p>
						</li>
					{/each}
				</ul>
				{#if tasks.cursor}
					<Button variant="outline" disabled={tasks.loadingMore} onclick={() => tasks.more()}
						>{tasks.loadingMore ? 'Memuat…' : 'Muat lagi'}</Button
					>
				{/if}
			{/if}
		</section>

		<section class="grid gap-3" aria-labelledby="judul-riwayat">
			<h2 id="judul-riwayat" class="text-lg font-medium">Riwayat</h2>
			{#if history.status === 'loading'}
				<Skeleton class="h-16" />
			{:else if history.status === 'failed'}
				<LoadError retry={() => history.reload()} />
			{:else}
				<ol class="grid gap-3 text-sm">
					{#each history.items as entry (entry.id)}
						{@const detail = entry.action === 'event.update' ? changed(entry.after_data) : ''}
						<li class="border-l-2 pl-3 wrap-anywhere">
							<p>
								<span class="font-medium">{entry.actor.display_name}</span>
								{activityLabel[entry.action] ?? entry.action}{detail ? `: ${detail}` : ''}
							</p>
							{#if entry.reason}
								<p class="whitespace-pre-wrap">Alasan: {entry.reason}</p>
							{/if}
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

	{#if dialog === 'edit'}
		<EventDialog
			{event}
			onclose={() => (dialog = null)}
			onsaved={(saved) => {
				dialog = null;
				show(saved);
				void history.refresh();
			}}
		/>
	{:else if dialog === 'task'}
		<TaskDialog
			task={null}
			{event}
			onclose={() => (dialog = null)}
			onsaved={() => {
				dialog = null;
				refresh();
			}}
		/>
	{:else if dialog}
		{@const action = dialog}
		{@const label = action === 'archive' ? 'Arsipkan' : 'Pulihkan'}
		<FormDialog
			title="{label} event"
			description="{event.title}. Alasan tersimpan di riwayat event."
			submitLabel={label}
			{form}
			dirty={reason !== ''}
			onsubmit={() => transition(action)}
			onclose={() => (dialog = null)}
		>
			<TextAreaField
				label="Alasan"
				maxlength={5000}
				bind:value={reason}
				error={form.error?.fields.reason}
			/>
		</FormDialog>
	{/if}
{/if}
