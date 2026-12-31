<script lang="ts">
	import { onDestroy } from 'svelte';
	import { beforeNavigate } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { Button, buttonVariants } from '#lib/components/ui/button/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { ApiError } from '#lib/api/errors.js';
	import { getSession } from '#lib/features/auth/session.svelte.js';
	import type { TaskEditor } from './editor.svelte.js';
	import { explain, type Task } from './tasks.svelte.js';
	import { UploadError, uploadFile } from './upload.js';

	type Upload = { file_id: string; upload_url: string };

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
	let problems = $state<string[]>([]);
	/** Unggahan yang terhenti karena jaringan atau server; files[0] memakai sesi lama bila ada. */
	let stalled = $state.raw<{ files: File[]; session?: Upload; message: string } | null>(null);

	async function choose(event: Event & { currentTarget: HTMLInputElement }) {
		const input = event.currentTarget;
		const chosen = [...(input.files ?? [])];
		// Memilih file yang sama lagi harus tetap memicu perubahan.
		input.value = '';
		problems = [];
		await upload(chosen);
	}

	async function upload(files: File[], old?: Upload) {
		const control = new AbortController();
		stalled = null;
		editor.uploading = true;
		try {
			for (const [index, file] of files.entries()) {
				sending = { name: file.name, control };
				ratio = 0;
				let current = index === 0 ? old : undefined;
				try {
					await send(file, control.signal, (started) => (current = started), current);
				} catch (error) {
					if (control.signal.aborted) return;
					if (!(error instanceof ApiError || error instanceof UploadError)) throw error;
					const reason =
						error instanceof ApiError
							? (Object.values(error.fields)[0] ?? explain(error))
							: error.message;
					const message = `${file.name}: ${reason}`;
					const temporary =
						error instanceof ApiError
							? error.status === 0 || error.status === 429 || error.status >= 500
							: error.resumable;
					if (temporary) {
						stalled = { files: files.slice(index), session: current, message };
						return;
					}
					// File lain tetap dikirim; yang ditolak disebutkan satu per satu.
					problems.push(message);
				}
			}
		} finally {
			sending = null;
			editor.uploading = !!stalled;
		}
	}

	async function send(
		file: File,
		signal: AbortSignal,
		onstart: (session: Upload) => void,
		old?: Upload
	) {
		const key = () => ({ 'Idempotency-Key': crypto.randomUUID() });
		const path = { id: task.id };
		let current = old;
		if (!current) {
			const started = await session.api.POST('/tasks/{id}/files', {
				params: { path, header: key() },
				body: { name: file.name, size: file.size },
				signal
			});
			current = started.data!.data;
			onstart(current);
		}
		await uploadFile(
			file,
			current.upload_url,
			(value) => (ratio = value),
			signal,
			undefined,
			!!old
		);
		const finished = await session.api.POST('/tasks/{id}/files/{file_id}/finish', {
			params: { path: { ...path, file_id: current.file_id }, header: key() },
			body: {},
			signal
		});
		editor.accept(finished.data!.data);
	}

	beforeNavigate(({ cancel, willUnload }) => {
		if (!editor.uploading) return;
		// Saat tab ditutup, cancel() memunculkan peringatan bawaan browser.
		if (willUnload || !confirm('Unggahan belum selesai. Tinggalkan halaman dan batalkan?'))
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
						{#if file.drive_id}
							<iframe
								class="aspect-video max-h-[70vh] w-full rounded-md bg-black"
								title="Pemutar {file.name}"
								src="https://drive.google.com/file/d/{file.drive_id}/preview"
								allow="fullscreen"
								loading="lazy"
							></iframe>
							<p class="text-sm text-muted-foreground">
								Video baru diproses Google beberapa menit sebelum dapat diputar. Muat ulang halaman
								nanti, atau unduh sekarang.
							</p>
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
								<div class="flex flex-wrap gap-2">
									{#if file.drive_id}
										<a
											class={buttonVariants({ variant: 'outline', size: 'sm' })}
											href="https://drive.google.com/file/d/{file.drive_id}/view"
											target="_blank"
											rel="noopener noreferrer">Buka di Google Drive</a
										>
										<a
											class={buttonVariants({ variant: 'outline', size: 'sm' })}
											href="https://drive.google.com/uc?export=download&id={file.drive_id}"
											target="_blank"
											rel="noopener noreferrer">Unduh<span class="sr-only"> {file.name}</span></a
										>
									{:else}
										<a
											class={buttonVariants({ variant: 'outline', size: 'sm' })}
											href="{resolve('/files/[task]/[file]', {
												task: task.id,
												file: file.id
											})}?download=1"
											download={file.name}>Unduh<span class="sr-only"> {file.name}</span></a
										>
									{/if}
									{#if editable}
										<Button
											variant="ghost"
											size="sm"
											aria-label="Hapus {file.name}"
											disabled={editor.form.pending || editor.uploading}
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
		{#if problems.length}
			<div role="alert" class="grid gap-1 text-sm wrap-anywhere text-destructive">
				{#each problems as problem, index (index)}<p>{problem}</p>{/each}
			</div>
		{/if}
		{#if sending}
			<div class="grid gap-2 rounded-lg border p-3 text-sm">
				<p class="wrap-anywhere">Mengunggah {sending.name} · {Math.floor(ratio * 100)}%</p>
				<progress class="h-2 w-full" max="1" value={ratio} aria-label="Kemajuan unggahan"
				></progress>
				<p class="text-muted-foreground">
					Biarkan halaman ini terbuka. Tombol aksi tugas aktif lagi setelah selesai.
				</p>
				<Button
					class="justify-self-start"
					variant="outline"
					size="sm"
					onclick={() => sending?.control.abort()}>Batalkan unggahan</Button
				>
			</div>
		{:else if stalled}
			{@const { files, session: old, message } = stalled}
			<div class="grid gap-2 rounded-lg border p-3 text-sm">
				<p role="alert" class="wrap-anywhere text-destructive">{message}</p>
				<p class="text-muted-foreground">
					Lanjutkan atau batalkan dahulu untuk memakai tombol aksi tugas.
				</p>
				<div class="flex flex-wrap gap-2">
					<Button size="sm" onclick={() => upload(files, old)}>Lanjutkan</Button>
					<Button
						variant="outline"
						size="sm"
						onclick={() => {
							stalled = null;
							editor.uploading = false;
						}}>Batalkan unggahan</Button
					>
				</div>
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
