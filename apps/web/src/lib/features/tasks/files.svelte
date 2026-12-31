<script lang="ts">
	import { onDestroy } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { beforeNavigate } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { Button, buttonVariants } from '#lib/components/ui/button/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { ApiError } from '#lib/api/errors.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import type { TaskEditor } from './editor.svelte.js';
	import { explain, type Task } from './tasks.svelte.js';
	import { UploadError, uploadFile } from './upload.js';

	let { editor }: { editor: TaskEditor } = $props();
	const session = getSession();
	const id = $props.id();
	const task = $derived(editor.task);
	const editable = $derived(task.allowed_actions.includes('edit'));
	const picker = {
		content: {
			label: 'Pilih video',
			accept: '.mp4,.mov',
			hint: 'MP4 atau MOV, maksimal 1 GB. Video baru menggantikan yang lama.'
		},
		flyer: {
			label: 'Pilih gambar',
			accept: '.png,.jpg,.jpeg,.webp',
			hint: 'PNG, JPG, atau WebP. Maksimal 10 file, masing-masing 25 MB.'
		},
		document: {
			label: 'Pilih dokumen',
			accept: '.xlsx,.docx,.pdf,.png,.jpg,.jpeg,.webp',
			hint: 'XLSX, DOCX, PDF, PNG, JPG, atau WebP. Maksimal 10 file, masing-masing 25 MB.'
		},
		other: null
	};
	const pick = $derived(editable && !task.needs_override_reason ? picker[task.kind] : null);

	let sending = $state.raw<{ name: string; control: AbortController } | null>(null);
	let ratio = $state(0);
	let problem = $state('');
	const unplayable = new SvelteSet<string>();

	async function choose(event: Event & { currentTarget: HTMLInputElement }) {
		const input = event.currentTarget;
		const chosen = [...(input.files ?? [])];
		// Memilih file yang sama lagi harus tetap memicu perubahan.
		input.value = '';
		problem = '';
		for (const file of chosen) {
			if (!(await upload(file))) return;
		}
	}

	async function upload(file: File): Promise<boolean> {
		const control = new AbortController();
		sending = { name: file.name, control };
		ratio = 0;
		const key = () => ({ 'Idempotency-Key': crypto.randomUUID() });
		const path = { id: task.id };
		try {
			const started = await session.api.POST('/tasks/{id}/files', {
				params: { path, header: key() },
				body: { name: file.name, size: file.size },
				signal: control.signal
			});
			const { file_id, upload_url } = started.data!.data;
			await uploadFile(file, upload_url, (value) => (ratio = value), control.signal);
			const finished = await session.api.POST('/tasks/{id}/files/{file_id}/finish', {
				params: { path: { ...path, file_id }, header: key() },
				body: {},
				signal: control.signal
			});
			editor.accept(finished.data!.data);
			return true;
		} catch (error) {
			if (control.signal.aborted) return false;
			if (error instanceof ApiError)
				problem = `${file.name}: ${Object.values(error.fields)[0] ?? explain(error)}`;
			else if (error instanceof UploadError) problem = `${file.name}: ${error.message}`;
			else throw error;
			return false;
		} finally {
			sending = null;
		}
	}

	beforeNavigate(({ cancel, willUnload }) => {
		if (!sending) return;
		// Saat tab ditutup, cancel() memunculkan peringatan bawaan browser.
		if (willUnload || !confirm('Unggahan masih berjalan. Tinggalkan halaman dan batalkan?'))
			cancel();
	});
	onDestroy(() => sending?.control.abort());

	function remove(file: Task['files'][number]) {
		if (!confirm(`Hapus ${file.name}? File tidak dapat dikembalikan.`)) return;
		void editor.submit(['file.delete', file.id], ({ path, header }) =>
			session.api.DELETE('/tasks/{id}/files/{file_id}', {
				params: {
					path: { ...path, file_id: file.id },
					header: { ...header, ...editor.deleteHeaders() }
				}
			})
		);
	}

	const megabytes = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 1 });
	const sizeLabel = (bytes: number) =>
		bytes < 100_000 ? `${Math.ceil(bytes / 1000)} KB` : `${megabytes.format(bytes / 1_000_000)} MB`;
</script>

{#if task.kind !== 'other' || task.files.length}
	<section class="grid grid-cols-[minmax(0,1fr)] gap-3" aria-labelledby="judul-file">
		<h2 id="judul-file" class="text-lg font-medium">File hasil kerja</h2>
		{#if task.files.length}
			<ul class="grid grid-cols-[minmax(0,1fr)] gap-3">
				{#each task.files as file (file.id)}
					{@const address = resolve('/files/[task]/[file]', { task: task.id, file: file.id })}
					<li class="grid grid-cols-[minmax(0,1fr)] gap-3 rounded-lg border p-3">
						{#if !file.removed_at && file.media_type.startsWith('video/')}
							{#if unplayable.has(file.id)}
								<p class="text-sm">
									Video tidak dapat diputar di browser ini. Unduh untuk menontonnya.
								</p>
							{:else}
								<!-- svelte-ignore a11y_media_has_caption -->
								<video
									class="max-h-[70vh] w-full rounded-md bg-black"
									controls
									playsinline
									preload="metadata"
									aria-label={file.name}
									src={address}
									onerror={() => unplayable.add(file.id)}
								></video>
							{/if}
						{:else if !file.removed_at && file.media_type.startsWith('image/')}
							<img
								class="max-h-[70vh] max-w-full rounded-md"
								src={address}
								alt={file.name}
								loading="lazy"
							/>
						{/if}
						<div class="flex flex-wrap items-center justify-between gap-2 text-sm">
							<p class="min-w-0 wrap-anywhere">
								<span class="font-medium">{file.name}</span>
								<span class="text-muted-foreground"
									>· {sizeLabel(file.size)} · {file.uploaded_by.display_name}</span
								>
							</p>
							{#if file.removed_at}
								<p class="text-muted-foreground">Video dihapus otomatis 7 hari setelah selesai.</p>
							{:else}
								<div class="flex gap-2">
									<a
										class={buttonVariants({ variant: 'outline', size: 'sm' })}
										href="{resolve('/files/[task]/[file]', {
											task: task.id,
											file: file.id
										})}?download=1"
										download={file.name}>Unduh<span class="sr-only"> {file.name}</span></a
									>
									{#if editable}
										<Button
											variant="ghost"
											size="sm"
											aria-label="Hapus {file.name}"
											disabled={editor.form.pending || !!sending}
											onclick={() => remove(file)}>Hapus</Button
										>
									{/if}
								</div>
							{/if}
						</div>
					</li>
				{/each}
			</ul>
		{:else if !pick}
			<p class="text-sm text-muted-foreground">Belum ada file.</p>
		{/if}
		{#if problem}<p role="alert" class="text-sm wrap-anywhere text-destructive">{problem}</p>{/if}
		{#if sending}
			<div class="grid gap-2 rounded-lg border p-3 text-sm">
				<p class="wrap-anywhere">Mengunggah {sending.name} · {Math.floor(ratio * 100)}%</p>
				<progress class="h-2 w-full" max="1" value={ratio} aria-label="Kemajuan unggahan"
				></progress>
				<p class="text-muted-foreground">Biarkan halaman ini terbuka sampai selesai.</p>
				<Button
					class="justify-self-start"
					variant="outline"
					size="sm"
					onclick={() => sending?.control.abort()}>Batalkan unggahan</Button
				>
			</div>
		{:else if pick}
			<div class="grid justify-items-start gap-2">
				<Label for={id}>{pick.label}</Label>
				<input
					{id}
					type="file"
					accept={pick.accept}
					multiple={task.kind !== 'content'}
					aria-describedby="{id}-petunjuk"
					class="max-w-full rounded-md text-sm outline-none file:mr-3 file:h-9 file:rounded-md file:border file:bg-background file:px-3 file:font-medium focus-visible:ring-3 focus-visible:ring-ring"
					onchange={choose}
				/>
				<p id="{id}-petunjuk" class="text-sm text-muted-foreground">{pick.hint}</p>
			</div>
		{/if}
	</section>
{/if}
