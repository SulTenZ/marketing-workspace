import { formatDate, formatInstant } from '#lib/shared/format.js';

type Deadline = { due_date?: string | null; due_at?: string | null };

const wita = new Intl.DateTimeFormat('en-CA', {
	timeZone: 'Asia/Makassar',
	year: 'numeric',
	month: '2-digit',
	day: '2-digit',
	hour: '2-digit',
	minute: '2-digit',
	hourCycle: 'h23'
});

/** Isian form selalu dalam WITA, apa pun timezone perangkat. */
export function toInputs({ due_date, due_at }: Deadline): { date: string; time: string } {
	if (!due_at) return { date: due_date ?? '', time: '' };
	const part = Object.fromEntries(
		wita.formatToParts(new Date(due_at)).map(({ type, value }) => [type, value])
	);
	return { date: `${part.year}-${part.month}-${part.day}`, time: `${part.hour}:${part.minute}` };
}

export const todayWita = () => toInputs({ due_at: new Date().toISOString() }).date;

export function fromInputs(date: string, time: string) {
	return date && time
		? { due_date: null, due_at: `${date}T${time}:00+08:00` }
		: { due_date: date || null, due_at: null };
}

export function deadlineLabel({ due_date, due_at }: Deadline): string {
	if (due_at) return formatInstant(due_at);
	return due_date ? formatDate(due_date) : 'Tanpa tenggat';
}
