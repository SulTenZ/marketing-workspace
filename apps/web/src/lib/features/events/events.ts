import type { components } from '#lib/api/generated/schema.js';

type Schemas = components['schemas'];
export type Event = Schemas['Event'];
export type CalendarItem = Schemas['CalendarItem'];
export type HijriDate = Schemas['HijriDate'];

export const categoryLabel: Record<Schemas['CalendarCategory'], string> = {
	event: 'Event',
	promo: 'Promo',
	content: 'Konten',
	meeting: 'Rapat',
	general: 'Umum',
	task: 'Tenggat tugas'
};
/** Semua warna memenuhi kontras 4,5:1 terhadap teks putih. */
export const categoryColor: Record<Schemas['CalendarCategory'], string> = {
	event: '#1d4ed8',
	promo: '#be123c',
	content: '#6d28d9',
	meeting: '#0f766e',
	general: '#475569',
	task: '#92400e'
};
export const scaleLabel = { large: 'Event besar', small: 'Event kecil' } as const;

const hijriMonths = [
	'Muharam',
	'Safar',
	'Rabiulawal',
	'Rabiulakhir',
	'Jumadilawal',
	'Jumadilakhir',
	'Rajab',
	'Syakban',
	'Ramadan',
	'Syawal',
	'Zulkaidah',
	'Zulhijah'
];
export const hijriMonth = ({ hijri_month }: HijriDate) => hijriMonths[hijri_month - 1];
