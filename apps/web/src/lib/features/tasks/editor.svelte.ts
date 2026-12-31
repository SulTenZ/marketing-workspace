import { toast } from 'svelte-sonner';
import { FormState } from '#lib/shared/form.svelte.js';
import { explain, type Task } from './tasks.svelte.js';

type Params = { path: { id: string }; header: { 'Idempotency-Key': string } };
type Body = { expected_version: number; admin_override_reason?: string };

/** Satu tugas yang sedang dibuka beserta perubahan kecil pada checklist dan file. */
export class TaskEditor {
	form = new FormState();
	task = $state.raw() as Task;
	/** Alasan Supervisor untuk perubahan di luar tugasnya sendiri. */
	reason = $state('');
	/** File sedang dikirim atau terhenti; aksi status menunggu agar hasil kerja lengkap. */
	uploading = $state(false);

	constructor(
		task: Task,
		private changed: (stale: boolean) => void
	) {
		this.task = task;
	}

	/** Respons polling yang lebih lama daripada hasil mutasi terakhir diabaikan. */
	show(next: Task) {
		if (next.version >= this.task.version) this.task = next;
	}

	/** Hasil mutasi di luar submit, misalnya unggahan yang selesai. */
	accept(next: Task) {
		this.show(next);
		this.changed(false);
	}

	/** DELETE tidak memiliki body; alasan dikirim percent-encoded karena header hanya ASCII. */
	deleteHeaders() {
		const reason = this.task.needs_override_reason ? encodeURIComponent(this.reason.trim()) : '';
		return {
			'If-Match': `"${this.task.version}"`,
			...(reason && { 'X-Admin-Override-Reason': reason })
		};
	}

	async submit(
		payload: unknown[],
		send: (params: Params, body: Body) => Promise<{ data?: { data: Task } }>
	): Promise<boolean> {
		const { id, version, needs_override_reason } = this.task;
		const saved = await this.form.submit([...payload, version, this.reason], async (key) => {
			const { data } = await send(
				{ path: { id }, header: { 'Idempotency-Key': key } },
				{
					expected_version: version,
					...(needs_override_reason && { admin_override_reason: this.reason.trim() })
				}
			);
			this.show(data!.data);
		});
		if (this.form.error) toast.error(explain(this.form.error));
		if (saved || this.form.error?.status === 409) this.changed(!saved);
		return saved;
	}
}
