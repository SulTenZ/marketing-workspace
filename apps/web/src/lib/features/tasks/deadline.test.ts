import { expect, it } from 'vitest';
import { deadlineLabel, fromInputs, toInputs } from './deadline';

it('tanggal tidak bergeser dan jam selalu WITA', () => {
	expect(toInputs({ due_date: '2026-11-07' })).toEqual({ date: '2026-11-07', time: '' });
	expect(deadlineLabel({ due_date: '2026-11-07' })).toBe('7 Nov 2026');
	// 16:30 UTC sudah hari berikutnya di WITA.
	expect(toInputs({ due_at: '2026-12-31T16:30:00Z' })).toEqual({
		date: '2027-01-01',
		time: '00:30'
	});
	expect(deadlineLabel({ due_at: '2026-12-31T16:30:00Z' })).toContain('1 Jan 2027');
});

it('isian menghasilkan tepat satu jenis tenggat', () => {
	expect(fromInputs('', '')).toEqual({ due_date: null, due_at: null });
	expect(fromInputs('2026-11-07', '')).toEqual({ due_date: '2026-11-07', due_at: null });
	expect(fromInputs('2026-11-07', '17:00')).toEqual({
		due_date: null,
		due_at: '2026-11-07T17:00:00+08:00'
	});
});
