<script lang="ts">
	import type { components } from '#lib/api/generated/schema.js';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { formatInstant } from '#lib/shared/format.js';
	import { PagedList } from '#lib/shared/paged.svelte.js';

	const session = getSession();
	const labels: Record<string, string> = {
		'user.bootstrap': 'Membuat Supervisor pertama',
		'user.create': 'Membuat akun',
		'user.update': 'Mengubah akun',
		'user.reset_password': 'Mereset password',
		'user.change_password': 'Mengganti password sendiri',
		'settings.update': 'Mengubah jam reminder'
	};
	let names = $state.raw<Record<string, string>>({});

	const list = new PagedList<components['schemas']['AuditLog']>(async (cursor) => {
		const [logs, users] = await Promise.all([
			session.api.GET('/admin/audit', { params: { query: { cursor } } }),
			session.api.GET('/users', { params: { query: { limit: 100 } } })
		]);
		names = Object.fromEntries(users.data!.data.map((user) => [user.id, user.display_name]));
		return logs.data!;
	});
	void list.reload();
	const name = (id: string | null) => (id ? (names[id] ?? 'Pengguna lain') : null);
</script>

<section class="mt-10 grid grid-cols-[minmax(0,1fr)] gap-4" aria-labelledby="judul-riwayat">
	<div class="flex items-center justify-between gap-3">
		<h2 id="judul-riwayat" class="text-lg font-medium">Riwayat administrasi</h2>
		<Button variant="outline" size="sm" onclick={() => list.reload()}>Segarkan</Button>
	</div>
	{#if list.status === 'loading'}
		<Skeleton class="h-32" />
	{:else if list.status === 'failed'}
		<LoadError retry={() => list.reload()} />
	{:else if list.items.length === 0}
		<p class="rounded-lg border p-8 text-center text-sm text-muted-foreground">
			Belum ada riwayat.
		</p>
	{:else}
		<div class="rounded-lg border">
			<Table.Root>
				<Table.Header>
					<Table.Row>
						<Table.Head>Aksi</Table.Head>
						<Table.Head>Akun</Table.Head>
						<Table.Head>Oleh</Table.Head>
						<Table.Head>Waktu</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each list.items as log (log.id)}
						<Table.Row>
							<Table.Cell>{labels[log.action] ?? log.action}</Table.Cell>
							<Table.Cell>{name(log.subject_user_id) ?? '—'}</Table.Cell>
							<Table.Cell>{name(log.actor_id) ?? 'Sistem'}</Table.Cell>
							<Table.Cell>{formatInstant(log.created_at)}</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		</div>
		{#if list.cursor}
			<Button variant="outline" disabled={list.loadingMore} onclick={() => list.more()}>
				{list.loadingMore ? 'Memuat…' : 'Muat lagi'}
			</Button>
		{/if}
	{/if}
</section>
