const instant = new Intl.DateTimeFormat('id-ID', {
	timeZone: 'Asia/Makassar',
	dateStyle: 'medium',
	timeStyle: 'short'
});

/** Selalu WITA, apa pun timezone perangkat. */
export const formatInstant = (value: string) => `${instant.format(new Date(value))} WITA`;

const day = new Intl.DateTimeFormat('id-ID', { timeZone: 'UTC', dateStyle: 'medium' });

const utcDay = (value: string) => new Date(`${value}T00:00:00Z`);

/** Tanggal tanpa jam; diformat sebagai UTC agar tidak bergeser di perangkat mana pun. */
export const formatDate = (value: string) => day.format(utcDay(value));

export const roleLabel = { supervisor: 'Supervisor', staff: 'Staff' } as const;

export const formatDateRange = (start: string, end: string) =>
	day.formatRange(utcDay(start), utcDay(end));
export const formatInstantRange = (start: string, end: string) =>
	`${instant.formatRange(new Date(start), new Date(end))} WITA`;
