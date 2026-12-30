<script lang="ts">
	import { toast } from 'svelte-sonner';
	import type { components } from '#lib/api/generated/schema.js';
	import Field from '#lib/components/feedback/field.svelte';
	import FormDialog from '#lib/components/feedback/form-dialog.svelte';
	import SelectField from '#lib/components/feedback/select-field.svelte';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { FormState } from '#lib/shared/form.svelte.js';

	type Account = components['schemas']['AdminUser'];
	let {
		account,
		onclose,
		onsaved
	}: { account: Account | null; onclose: () => void; onsaved: () => void } = $props();

	const session = getSession();
	const form = new FormState();
	const initial = () => ({
		username: account?.username ?? '',
		display_name: account?.display_name ?? '',
		email: account?.email ?? '',
		role: account?.role ?? 'staff',
		status: account?.is_active === false ? 'inactive' : 'active',
		password: ''
	});
	let draft = $state(initial());
	const dirty = $derived(JSON.stringify(draft) !== JSON.stringify(initial()));
	const errors = $derived(form.error?.fields ?? {});

	async function save() {
		const common = {
			username: draft.username.trim(),
			display_name: draft.display_name.trim(),
			email: draft.email.trim() || null,
			role: draft.role
		};
		const saved = await form.submit([account?.version, draft], (key) => {
			const header = { 'Idempotency-Key': key };
			return account
				? session.api.PATCH('/admin/users/{id}', {
						params: { path: { id: account.id }, header },
						body: {
							...common,
							is_active: draft.status === 'active',
							expected_version: account.version
						}
					})
				: session.api.POST('/admin/users', {
						params: { header },
						body: { ...common, temporary_password: draft.password }
					});
		});
		if (!saved) return;
		toast.success(account ? 'Perubahan akun disimpan.' : 'Akun dibuat.');
		// Mengubah peran sendiri mencabut sesi ini; muat ulang identitas.
		if (account?.id === session.user?.id) await session.load();
		onsaved();
	}
</script>

<FormDialog
	title={account ? `Ubah ${account.display_name}` : 'Tambah pengguna'}
	description={account
		? 'Mengubah peran atau menonaktifkan akun akan mengeluarkan pengguna dari semua perangkat.'
		: 'Pengguna wajib mengganti password sementara saat pertama masuk.'}
	submitLabel={account ? 'Simpan' : 'Buat akun'}
	{form}
	{dirty}
	onsubmit={save}
	{onclose}
>
	<Field
		label="Nama tampilan"
		autocomplete="off"
		bind:value={draft.display_name}
		error={errors.display_name}
	/>
	<Field
		label="Username"
		autocomplete="off"
		autocapitalize="none"
		hint="Tanpa spasi atau @."
		bind:value={draft.username}
		error={errors.username}
	/>
	<Field
		label="Email (opsional)"
		type="email"
		autocomplete="off"
		bind:value={draft.email}
		error={errors.email}
	/>
	<SelectField
		label="Peran"
		bind:value={draft.role}
		error={errors.role}
		options={[
			{ value: 'staff', label: 'Staff' },
			{ value: 'supervisor', label: 'Supervisor' }
		]}
	/>
	{#if account}
		<SelectField
			label="Status akun"
			bind:value={draft.status}
			error={errors.is_active}
			options={[
				{ value: 'active', label: 'Aktif' },
				{ value: 'inactive', label: 'Nonaktif' }
			]}
		/>
	{:else}
		<Field
			label="Password sementara"
			type="password"
			autocomplete="new-password"
			hint="Minimal 12 karakter. Sampaikan langsung ke pengguna."
			bind:value={draft.password}
			error={errors.temporary_password}
		/>
	{/if}
</FormDialog>
