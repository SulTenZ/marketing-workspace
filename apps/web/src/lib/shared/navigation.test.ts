import { expect, it } from 'vitest';
import { safeNext } from './navigation';

it.each([
	['/settings/users?x=1#a', '/settings/users?x=1#a'],
	[null, '/'],
	['', '/'],
	['https://jahat.test/', '/'],
	['//jahat.test/', '/'],
	['/\\jahat.test/', '/'],
	['/\t/jahat.test/', '/'],
	['javascript:alert(1)', '/'],
	['/login?next=/login', '/'],
	['/..//jahat.test', '/']
])('safeNext(%j) menjadi %j', (value, expected) => {
	expect(safeNext(value, 'https://web.test')).toBe(expected);
});
