<script lang="ts">
	import type { components } from '#lib/api/generated/schema.js';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { roleLabel } from '#lib/shared/format.js';
	import { PagedList } from '#lib/shared/paged.svelte.js';
	import AccountDialog from './account-dialog.svelte';
	import ResetDialog from './reset-dialog.svelte';

	type Account = components['schemas']['AdminUser'];
	const session = getSession();
	const list = new PagedList<Account>(
		async (cursor) =>
			(await session.api.GET('/admin/users', { params: { query: { cursor } } })).data!
	);
	void list.reload();

	let dialog = $state.raw<{ kind: 'account' | 'reset'; account: Account | null } | null>(null);
	const close = () => (dialog = null);
	const saved = () => {
		close();
		void list.reload();
	};
</script>

<div class="flex flex-wrap items-center justify-between gap-3">
	<h1 class="text-2xl font-semibold tracking-tight">Pengguna</h1>
	<Button onclick={() => (dialog = { kind: 'account', account: null })}>Tambah pengguna</Button>
</div>

<div class="mt-6 grid gap-4">
	{#if list.status === 'loading'}
		<div role="status" aria-label="Memuat pengguna" class="grid gap-3">
			<Skeleton class="h-20" /><Skeleton class="h-20" />
		</div>
	{:else if list.status === 'failed'}
		<LoadError retry={() => list.reload()} />
	{:else}
		<ul class="divide-y rounded-lg border">
			{#each list.items as account (account.id)}
				<li class="flex flex-wrap items-center justify-between gap-4 p-4">
					<div class="min-w-0">
						<p class="flex flex-wrap items-center gap-2 font-medium wrap-anywhere">
							{account.display_name}
							<Badge variant="secondary">{roleLabel[account.role]}</Badge>
							{#if !account.is_active}<Badge variant="outline">Nonaktif</Badge>{/if}
							{#if account.must_change_password}
								<Badge variant="outline">Password sementara</Badge>
							{/if}
						</p>
						<p class="mt-1 text-sm wrap-anywhere text-muted-foreground">
							{account.username}{account.email ? ` · ${account.email}` : ''}
						</p>
					</div>
					<div class="flex gap-2">
						<Button
							variant="outline"
							size="sm"
							aria-label="Ubah {account.display_name}"
							onclick={() => (dialog = { kind: 'account', account })}>Ubah</Button
						>
						{#if account.id !== session.user?.id}
							<Button
								variant="outline"
								size="sm"
								aria-label="Reset password {account.display_name}"
								onclick={() => (dialog = { kind: 'reset', account })}>Reset password</Button
							>
						{/if}
					</div>
				</li>
			{/each}
		</ul>
		{#if list.cursor}
			<Button variant="outline" disabled={list.loadingMore} onclick={() => list.more()}>
				{list.loadingMore ? 'Memuat…' : 'Muat lagi'}
			</Button>
		{/if}
	{/if}
</div>

{#if dialog?.kind === 'account'}
	<AccountDialog account={dialog.account} onclose={close} onsaved={saved} />
{:else if dialog?.account}
	<ResetDialog account={dialog.account} onclose={close} onsaved={saved} />
{/if}
