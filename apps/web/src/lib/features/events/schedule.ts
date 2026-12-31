import { toInputs as instantInputs } from '#lib/features/tasks/deadline.js';
import { formatDateRange, formatInstantRange } from '#lib/shared/format.js';

export type Schedule = {
	is_all_day: boolean;
	start_date?: string | null;
	end_date?: string | null;
	starts_at?: string | null;
	ends_at?: string | null;
};

/** Menggeser tanggal kalender tanpa melibatkan timezone perangkat. */
export function addDays(date: string, days: number): string {
	const day = new Date(`${date}T00:00:00Z`);
	day.setUTCDate(day.getUTCDate() + days);
	return day.toISOString().slice(0, 10);
}

/** Isian memakai tanggal selesai inklusif; server menyimpannya eksklusif. */
export function toInputs(schedule: Schedule) {
	const { start_date, end_date, starts_at, ends_at } = schedule;
	if (schedule.is_all_day)
		return {
			allDay: true,
			startDate: start_date!,
			endDate: addDays(end_date!, -1),
			startTime: '',
			endTime: ''
		};
	const start = instantInputs({ due_at: starts_at });
	const end = instantInputs({ due_at: ends_at });
	return {
		allDay: false,
		startDate: start.date,
		endDate: end.date,
		startTime: start.time,
		endTime: end.time
	};
}

export function fromInputs(inputs: ReturnType<typeof toInputs>) {
	const { allDay, startDate, endDate, startTime, endTime } = inputs;
	const at = (date: string, time: string) => (date && time ? `${date}T${time}:00+08:00` : null);
	return {
		is_all_day: allDay,
		start_date: (allDay && startDate) || null,
		end_date: allDay && endDate ? addDays(endDate, 1) : null,
		starts_at: allDay ? null : at(startDate, startTime),
		ends_at: allDay ? null : at(endDate, endTime)
	};
}

export function scheduleLabel(schedule: Schedule): string {
	return schedule.is_all_day
		? formatDateRange(schedule.start_date!, addDays(schedule.end_date!, -1))
		: formatInstantRange(schedule.starts_at!, schedule.ends_at!);
}

const monthName = new Intl.DateTimeFormat('id-ID', {
	timeZone: 'UTC',
	month: 'long',
	year: 'numeric'
});

/** Rentang yang tampil (akhir eksklusif) serta tanggal tujuan tombol navigasi. */
export function period(view: 'month' | 'week', date: string) {
	const monday = (day: string) =>
		addDays(day, -((new Date(`${day}T00:00:00Z`).getUTCDay() + 6) % 7));
	if (view === 'week') {
		const start = monday(date);
		return {
			start,
			end: addDays(start, 7),
			previous: addDays(date, -7),
			next: addDays(date, 7),
			title: formatDateRange(start, addDays(start, 6))
		};
	}
	const first = `${date.slice(0, 7)}-01`;
	const start = monday(first);
	return {
		start,
		end: addDays(start, 42),
		previous: `${addDays(first, -1).slice(0, 7)}-01`,
		next: `${addDays(first, 31).slice(0, 7)}-01`,
		title: monthName.format(new Date(`${first}T00:00:00Z`))
	};
}
