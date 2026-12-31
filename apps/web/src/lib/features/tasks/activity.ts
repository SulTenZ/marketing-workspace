export const activityLabel: Record<string, string> = {
	'task.create': 'membuat tugas',
	'task.update': 'mengubah tugas',
	'task.start': 'mulai mengerjakan',
	'task.return_to_todo': 'mengembalikan ke Belum Dimulai',
	'task.complete': 'menandai selesai',
	'task.archive': 'mengarsipkan tugas',
	'task.restore': 'memulihkan tugas',
	'checklist.add': 'menambah checklist',
	'checklist.update': 'memperbarui checklist',
	'checklist.delete': 'menghapus checklist',
	'checklist.reorder': 'mengurutkan checklist',
	'link.add': 'menambah link',
	'link.delete': 'menghapus link',
	'comment.add': 'berkomentar',
	'comment.update': 'mengubah komentar',
	'comment.delete': 'menghapus komentar'
};

const fieldLabel: Record<string, string> = {
	title: 'judul',
	description: 'deskripsi',
	assignee_id: 'penanggung jawab',
	priority: 'prioritas',
	due_date: 'tenggat',
	due_at: 'tenggat'
};

/** Ringkasan field yang berubah; nilai lengkap tetap tersimpan di server. */
export function changeSummary(action: string, after: Record<string, unknown> | null): string {
	if (!after) return '';
	if (typeof after.label === 'string') return after.label;
	if (action !== 'task.update') return '';
	const names = Object.keys(after).flatMap((name) => fieldLabel[name] ?? []);
	return [...new Set(names)].join(', ');
}
