import { describe, expect, it } from 'vitest';
import { fromInputs, period, scheduleLabel, toInputs } from './schedule.js';

const allDay = {
	is_all_day: true,
	start_date: '2026-12-31',
	end_date: '2027-01-02',
	starts_at: null,
	ends_at: null
};
const timed = {
	is_all_day: false,
	start_date: null,
	end_date: null,
	starts_at: '2026-11-07T16:30:00Z',
	ends_at: '2026-11-08T01:00:00Z'
};

describe('jadwal event', () => {
	it('menampilkan tanggal selesai inklusif dan mengirimnya eksklusif', () => {
		const inputs = toInputs(allDay);
		expect(inputs).toEqual({
			allDay: true,
			startDate: '2026-12-31',
			endDate: '2027-01-01',
			startTime: '',
			endTime: ''
		});
		expect(fromInputs(inputs)).toEqual(allDay);
	});

	it('memakai jam WITA apa pun timezone perangkat', () => {
		const inputs = toInputs(timed);
		expect(inputs).toEqual({
			allDay: false,
			startDate: '2026-11-08',
			endDate: '2026-11-08',
			startTime: '00:30',
			endTime: '09:00'
		});
		expect(fromInputs(inputs)).toMatchObject({
			starts_at: '2026-11-08T00:30:00+08:00',
			ends_at: '2026-11-08T09:00:00+08:00',
			start_date: null
		});
	});

	it('mengirim null untuk isian yang belum lengkap agar server menunjuk field-nya', () => {
		const empty = { startDate: '', endDate: '', startTime: '', endTime: '' };
		expect(fromInputs({ allDay: true, ...empty })).toMatchObject({
			start_date: null,
			end_date: null
		});
		expect(fromInputs({ allDay: false, ...empty, startDate: '2026-11-08' })).toMatchObject({
			starts_at: null
		});
	});

	it('meringkas jadwal', () => {
		expect(scheduleLabel(allDay)).toMatch(/^31 Des 2026\s–\s1 Jan 2027$/);
		expect(scheduleLabel({ ...allDay, end_date: '2027-01-01' })).toBe('31 Des 2026');
		expect(scheduleLabel(timed)).toMatch(/^8 Nov 2026\s00\.30–09\.00 WITA$/);
	});
});

describe('rentang kalender', () => {
	it('mencakup minggu utuh Senin-Minggu di sekitar bulan', () => {
		expect(period('month', '2026-11-17')).toEqual({
			start: '2026-10-26',
			end: '2026-12-07',
			previous: '2026-10-01',
			next: '2026-12-01',
			title: 'November 2026'
		});
		// Bulan yang dimulai hari Senin dan pergantian tahun.
		expect(period('month', '2027-02-28')).toMatchObject({
			start: '2027-02-01',
			next: '2027-03-01'
		});
		expect(period('month', '2026-12-31')).toMatchObject({ next: '2027-01-01' });
	});

	it('memakai satu minggu untuk tampilan minggu', () => {
		expect(period('week', '2027-01-03')).toEqual({
			start: '2026-12-28',
			end: '2027-01-04',
			previous: '2026-12-27',
			next: '2027-01-10',
			title: expect.stringMatching(/^28 Des 2026\s–\s3 Jan 2027$/)
		});
	});
});
