<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import Field from '#lib/components/feedback/field.svelte';
	import FormError from '#lib/components/feedback/form-error.svelte';
	import AuthCard from '#lib/components/layout/auth-card.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { FormState } from '#lib/shared/form.svelte.js';
	import { safeNext } from '#lib/shared/navigation.js';

	const session = getSession();
	const form = new FormState();
	let identifier = $state('');
	let password = $state('');

	$effect(() => {
		if (!session.user) return;
		const next = safeNext(page.url.searchParams.get('next'), page.url.origin);
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- safeNext hanya mengembalikan path internal
		void goto(session.user.must_change_password ? resolve('/change-password') : next, {
			replaceState: true
		});
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		await form.submit(null, () => session.login(identifier.trim(), password));
		password = '';
	}
</script>

<svelte:head><title>Masuk · Unggulmart Marketing Workspace</title></svelte:head>

<AuthCard title="Masuk" description="Gunakan akun yang dibuatkan Supervisor.">
	<form class="grid gap-4" onsubmit={submit} novalidate>
		<FormError message={form.message} />
		<Field
			label="Username atau email"
			name="identifier"
			autocomplete="username"
			autocapitalize="none"
			spellcheck={false}
			bind:value={identifier}
			error={form.error?.fields.identifier}
		/>
		<Field
			label="Password"
			name="password"
			type="password"
			autocomplete="current-password"
			bind:value={password}
			error={form.error?.fields.password}
		/>
		<Button type="submit" disabled={form.pending}>{form.pending ? 'Memeriksa…' : 'Masuk'}</Button>
	</form>
</AuthCard>
