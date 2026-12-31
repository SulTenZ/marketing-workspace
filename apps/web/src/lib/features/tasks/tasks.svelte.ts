import { toast } from 'svelte-sonner';
import type { ApiError } from '#lib/api/errors.js';
import type { components } from '#lib/api/generated/schema.js';
import type { Session } from '#lib/features/auth/session.svelte.js';
import { FormState } from '#lib/shared/form.svelte.js';

type Schemas = components['schemas'];
export type Task = Schemas['Task'];
export type TaskSummary = Schemas['TaskSummary'];
export type Status = Schemas['TaskStatus'];
export type Person = Schemas['UserSummary'];
/** Aksi tanpa isian selain alasan; edit, komentar, dan keputusan review memiliki form sendiri. */
export type Transition = Exclude<
	Schemas['TaskAction'],
	'edit' | 'comment' | 'request_review' | 'approve' | 'request_changes' | 'cancel_review'
>;

export const statusLabel: Record<Status, string> = {
	todo: 'Belum Dimulai',
	in_progress: 'Dikerjakan',
	review: 'Menunggu Review',
	done: 'Selesai'
};
export const priorityLabel = { low: 'Rendah', medium: 'Sedang', high: 'Tinggi' } as const;
export const transitionLabel: Record<Transition, string> = {
	start: 'Mulai',
	complete: 'Tandai Selesai',
	return_to_todo: 'Kembalikan ke Belum Dimulai',
	archive: 'Arsipkan',
	restore: 'Pulihkan',
	reopen: 'Buka Kembali'
};
const done: Record<Transition, string> = {
	start: 'Tugas dimulai.',
	complete: 'Tugas selesai.',
	return_to_todo: 'Tugas dikembalikan.',
	archive: 'Tugas diarsipkan.',
	restore: 'Tugas dipulihkan.',
	reopen: 'Tugas dibuka kembali.'
};

export async function activePeople(session: Session): Promise<Person[]> {
	const { data } = await session.api.GET('/users', {
		params: { query: { active: true, limit: 100 } }
	});
	return data!.data;
}

/** Pesan lengkap untuk toast, termasuk item checklist yang menghalangi. */
export function explain(error: ApiError): string {
	const details = Object.values(error.fields);
	return details.length ? `${error.message} ${details.slice(0, 3).join(', ')}` : error.message;
}

/** Menjalankan aksi status dari tombol maupun drag, dengan aturan dan pesan yang sama. */
export class TaskRunner {
	form = new FormState();
	/** Aksi yang menunggu alasan dari pengguna. */
	asking = $state.raw<{ task: TaskSummary; action: Transition } | null>(null);

	constructor(
		private session: Session,
		private changed: (task: Task | null) => void
	) {}

	async begin(task: TaskSummary, action: Transition) {
		if (action !== 'start' && action !== 'complete') {
			this.form = new FormState();
			this.asking = { task, action };
			return;
		}
		if (await this.run(task, action)) return;
		if (!this.form.error) return;
		toast.error(explain(this.form.error));
		// Data di layar mungkin basi.
		if (this.form.error.status === 409) this.changed(null);
	}

	async run(task: TaskSummary, action: Transition, reason = ''): Promise<boolean> {
		let result: Task | null = null;
		const saved = await this.form.submit([task.id, task.version, action, reason], async (key) => {
			const params = { path: { id: task.id }, header: { 'Idempotency-Key': key } };
			const expected_version = task.version;
			const slug = action.replaceAll('_', '-');
			const { data } =
				action === 'start' || action === 'complete'
					? await this.session.api.POST(`/tasks/{id}/${slug}` as '/tasks/{id}/start', {
							params,
							body: { expected_version }
						})
					: await this.session.api.POST(`/tasks/{id}/${slug}` as '/tasks/{id}/archive', {
							params,
							body: { expected_version, reason }
						});
			result = data!.data;
		});
		if (!saved) return false;
		toast.success(done[action]);
		this.asking = null;
		this.changed(result);
		return true;
	}
}
