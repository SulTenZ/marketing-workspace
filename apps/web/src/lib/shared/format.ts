const instant = new Intl.DateTimeFormat('id-ID', {
	timeZone: 'Asia/Makassar',
	dateStyle: 'medium',
	timeStyle: 'short'
});

/** Selalu WITA, apa pun timezone perangkat. */
export const formatInstant = (value: string) => `${instant.format(new Date(value))} WITA`;

export const roleLabel = { supervisor: 'Supervisor', staff: 'Staff' } as const;
