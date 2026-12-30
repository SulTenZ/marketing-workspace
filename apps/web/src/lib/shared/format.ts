const instant = new Intl.DateTimeFormat('id-ID', {
	timeZone: 'Asia/Makassar',
	dateStyle: 'medium',
	timeStyle: 'short'
});

/** Selalu WITA, apa pun timezone perangkat. */
export const formatInstant = (value: string) => `${instant.format(new Date(value))} WITA`;

const day = new Intl.DateTimeFormat('id-ID', { timeZone: 'UTC', dateStyle: 'medium' });

/** Tanggal tanpa jam; diformat sebagai UTC agar tidak bergeser di perangkat mana pun. */
export const formatDate = (value: string) => day.format(new Date(`${value}T00:00:00Z`));

export const roleLabel = { supervisor: 'Supervisor', staff: 'Staff' } as const;
