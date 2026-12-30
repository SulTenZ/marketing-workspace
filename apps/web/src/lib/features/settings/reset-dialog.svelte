<script lang="ts">
	import { toast } from 'svelte-sonner';
	import type { components } from '#lib/api/generated/schema.js';
	import Field from '#lib/components/feedback/field.svelte';
	import FormDialog from '#lib/components/feedback/form-dialog.svelte';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { FormState } from '#lib/shared/form.svelte.js';

	let {
		account,
		onclose,
		onsaved
	}: {
		account: components['schemas']['AdminUser'];
		onclose: () => void;
		onsaved: () => void;
	} = $props();

	const session = getSession();
	const form = new FormState();
	let password = $state('');

	async function save() {
		const body = { temporary_password: password, expected_version: account.version };
		const saved = await form.submit(body, (key) =>
			session.api.POST('/admin/users/{id}/reset-password', {
				params: { path: { id: account.id }, header: { 'Idempotency-Key': key } },
				body
			})
		);
		if (!saved) return;
		toast.success(`Password ${account.display_name} direset.`);
		onsaved();
	}
</script>

<FormDialog
	title="Reset password {account.display_name}"
	description="Pengguna dikeluarkan dari semua perangkat dan wajib mengganti password ini."
	submitLabel="Reset password"
	{form}
	dirty={password !== ''}
	onsubmit={save}
	{onclose}
>
	<Field
		label="Password sementara"
		type="password"
		autocomplete="new-password"
		hint="Minimal 12 karakter. Sampaikan langsung ke pengguna."
		bind:value={password}
		error={form.error?.fields.temporary_password}
	/>
</FormDialog>
