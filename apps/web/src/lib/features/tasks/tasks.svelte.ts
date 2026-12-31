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
/** Aksi yang mengubah status atau arsip; edit dan komentar memiliki form sendiri. */
export type Transition = Exclude<Schemas['TaskAction'], 'edit' | 'comment'>;

export const statusLabel: Record<Status, string> = {
	todo: 'Belum Dimulai',
	in_progress: 'Dikerjakan',
	review: 'Menunggu Review',
	done: 'Selesai'
};
export const priorityLabel = { low: 'Rendah', medium: 'Sedang', high: 'Tinggi' } as const;
export const kindLabel: Record<Schemas['TaskKind'], string> = {
	content: 'Konten',
	flyer: 'Flyer',
	document: 'Dokumen',
	other: 'Lainnya'
};
export const mustReview = 'Konten dan flyer dari Staff harus disetujui Supervisor.';
export const transitionLabel: Record<Transition, string> = {
	start: 'Mulai',
	complete: 'Tandai Selesai',
	return_to_todo: 'Kembalikan ke Belum Dimulai',
	archive: 'Arsipkan',
	restore: 'Pulihkan',
	reopen: 'Buka Kembali',
	request_review: 'Minta Review',
	approve: 'Setujui',
	request_changes: 'Minta Revisi',
	cancel_review: 'Batalkan Review'
};
const done: Record<Transition, string> = {
	start: 'Tugas dimulai.',
	complete: 'Tugas selesai.',
	return_to_todo: 'Tugas dikembalikan.',
	archive: 'Tugas diarsipkan.',
	restore: 'Tugas dipulihkan.',
	reopen: 'Tugas dibuka kembali.',
	request_review: 'Review diminta.',
	approve: 'Tugas disetujui.',
	request_changes: 'Revisi diminta.',
	cancel_review: 'Review dibatalkan.'
};

/** Aksi yang langsung jalan tanpa dialog. */
const immediate: Transition[] = ['start', 'complete', 'approve'];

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
	/** Aksi yang menunggu alasan, catatan, atau reviewer dari pengguna. */
	asking = $state.raw<{ task: TaskSummary; action: Transition } | null>(null);

	constructor(
		private session: Session,
		private changed: (task: Task | null) => void
	) {}

	async begin(task: TaskSummary, action: Transition) {
		if (!immediate.includes(action)) {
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

	/** input adalah alasan, catatan revisi, atau id reviewer sesuai aksinya. */
	async run(task: TaskSummary | Task, action: Transition, input = ''): Promise<boolean> {
		let result: Task | null = null;
		const saved = await this.form.submit([task.id, task.version, action, input], async (key) => {
			result = (await this.send(task, action, input, key)).data!.data;
		});
		if (!saved) return false;
		toast.success(done[action]);
		this.asking = null;
		this.changed(result);
		return true;
	}

	private async send(task: TaskSummary | Task, action: Transition, input: string, key: string) {
		const { api } = this.session;
		const header = { 'Idempotency-Key': key };
		const params = { path: { id: task.id }, header };
		const expected_version = task.version;
		switch (action) {
			case 'start':
			case 'complete':
				return api.POST(`/tasks/{id}/${action}` as '/tasks/{id}/start', {
					params,
					body: { expected_version }
				});
			case 'request_review':
				return api.POST('/tasks/{id}/request-review', {
					params,
					body: { expected_version, reviewer_id: input }
				});
			case 'approve':
			case 'request_changes':
			case 'cancel_review': {
				// Kartu tidak membawa putaran; expected_version tetap menolak kartu yang basi.
				const { reviews } =
					'reviews' in task
						? task
						: (await api.GET('/tasks/{id}', { params: { path: { id: task.id } } })).data!.data;
				const review = { params: { path: { id: task.id, review_id: reviews[0].id }, header } };
				if (action === 'approve')
					return api.POST('/tasks/{id}/reviews/{review_id}/approve', {
						...review,
						body: { expected_version }
					});
				if (action === 'request_changes')
					return api.POST('/tasks/{id}/reviews/{review_id}/request-changes', {
						...review,
						body: { expected_version, note: input }
					});
				return api.POST('/tasks/{id}/reviews/{review_id}/cancel', {
					...review,
					body: { expected_version, reason: input }
				});
			}
			default:
				return api.POST(`/tasks/{id}/${action.replaceAll('_', '-')}` as '/tasks/{id}/archive', {
					params,
					body: { expected_version, reason: input }
				});
		}
	}
}
