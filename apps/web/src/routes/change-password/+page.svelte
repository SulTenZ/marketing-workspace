<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { toast } from 'svelte-sonner';
	import Field from '#lib/components/feedback/field.svelte';
	import FormError from '#lib/components/feedback/form-error.svelte';
	import AuthCard from '#lib/components/layout/auth-card.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { FormState } from '#lib/shared/form.svelte.js';

	const session = getSession();
	const form = new FormState();
	let current = $state('');
	let next = $state('');
	let repeated = $state('');
	let mismatch = $state(false);

	$effect(() => {
		if (!session.user) void goto(resolve('/login'), { replaceState: true });
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		mismatch = next !== repeated;
		if (mismatch) return;
		if (await form.submit(null, () => session.changePassword(current, next))) {
			toast.success('Password diganti. Perangkat lain sudah dikeluarkan.');
			await goto(resolve('/(app)'));
		}
	}
</script>

<svelte:head><title>Ganti password · Unggulmart Marketing Workspace</title></svelte:head>

{#if session.user}
	<AuthCard
		title="Ganti password"
		description={session.user.must_change_password
			? 'Password Anda masih sementara. Ganti dulu sebelum melanjutkan.'
			: 'Semua perangkat lain akan dikeluarkan.'}
	>
		<form class="grid gap-4" onsubmit={submit} novalidate>
			<FormError message={form.error?.code === 'VALIDATION_FAILED' ? null : form.message} />
			<input type="text" autocomplete="username" value={session.user.username} hidden readonly />
			<Field
				label="Password saat ini"
				type="password"
				autocomplete="current-password"
				bind:value={current}
				error={form.error?.fields.current_password}
			/>
			<Field
				label="Password baru"
				type="password"
				autocomplete="new-password"
				hint="Minimal 12 karakter. Gabungan beberapa kata lebih mudah diingat."
				bind:value={next}
				error={form.error?.fields.new_password}
			/>
			<Field
				label="Ulangi password baru"
				type="password"
				autocomplete="new-password"
				bind:value={repeated}
				error={mismatch ? 'Password baru tidak sama.' : undefined}
			/>
			<Button type="submit" disabled={form.pending}>
				{form.pending ? 'Menyimpan…' : 'Ganti password'}
			</Button>
			{#if session.user.must_change_password}
				<Button variant="ghost" onclick={() => session.logout()}>Keluar</Button>
			{:else}
				<Button variant="ghost" href={resolve('/(app)/settings/profile')}>Batal</Button>
			{/if}
		</form>
	</AuthCard>
{/if}
