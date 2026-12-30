<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { ApiError } from '#lib/api/errors.js';
	import type { components } from '#lib/api/generated/schema.js';
	import Field from '#lib/components/feedback/field.svelte';
	import FormError from '#lib/components/feedback/form-error.svelte';
	import LoadError from '#lib/components/feedback/load-error.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import { FormState } from '#lib/shared/form.svelte.js';

	const session = getSession();
	const form = new FormState();
	let settings = $state.raw<components['schemas']['SettingsEnvelope']['data'] | null>(null);
	let failed = $state(false);
	let time = $state('');

	function show(next: NonNullable<typeof settings>) {
		settings = next;
		time = next.default_reminder_time;
	}

	async function load() {
		failed = false;
		form.error = null;
		try {
			show((await session.api.GET('/admin/settings')).data!.data);
		} catch (error) {
			if (!(error instanceof ApiError)) throw error;
			failed = true;
		}
	}
	void load();

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		const body = { default_reminder_time: time, expected_version: settings!.version };
		const saved = await form.submit(body, async (key) => {
			const { data } = await session.api.PATCH('/admin/settings', {
				params: { header: { 'Idempotency-Key': key } },
				body
			});
			show(data!.data);
		});
		if (saved) toast.success('Jam reminder disimpan.');
	}
</script>

<section class="mt-6 grid max-w-md gap-4" aria-labelledby="judul-reminder">
	<h2 id="judul-reminder" class="text-lg font-medium">Jam reminder</h2>
	{#if failed}
		<LoadError retry={load} />
	{:else if !settings}
		<Skeleton class="h-16" />
	{:else}
		<form class="grid gap-4" onsubmit={submit} novalidate>
			<FormError message={form.message} />
			{#if form.error?.code === 'VERSION_CONFLICT'}
				<Button variant="outline" onclick={load}>Muat data terbaru</Button>
			{/if}
			<Field
				label="Jam default (WITA)"
				type="time"
				hint="Dipakai saat agenda baru tidak menentukan jam reminder sendiri."
				bind:value={time}
				error={form.error?.fields.default_reminder_time}
			/>
			<Button
				type="submit"
				class="justify-self-start"
				disabled={form.pending || time === settings.default_reminder_time}
			>
				{form.pending ? 'Menyimpan…' : 'Simpan'}
			</Button>
		</form>
	{/if}
</section>
