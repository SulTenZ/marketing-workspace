import { execFileSync, spawnSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { setTimeout as sleep } from 'node:timers/promises';

// PostgreSQL sekali pakai: port loopback acak, data di memori, container selalu dihapus.
const image =
  'postgres:17-alpine@sha256:84962f84a57fd2e6333de040999ad81cb6497e10bbf428579955fec06c5db325';
const password = randomUUID();
const docker = (...args) => execFileSync('docker', args, { encoding: 'utf8' }).trim();

let id;
let status = 1;
try {
  id = docker(
    'run', '-d', '--rm', '-p', '127.0.0.1::5432', '--tmpfs', '/var/lib/postgresql/data',
    '-e', `POSTGRES_PASSWORD=${password}`, image,
  );
  // -h memaksa TCP: server sementara saat inisialisasi hanya membuka unix socket.
  const ready = () =>
    spawnSync('docker', ['exec', id, 'pg_isready', '-q', '-h', '127.0.0.1']).status === 0;
  for (let tries = 0; !ready(); tries++) {
    if (tries === 60) throw new Error('PostgreSQL tidak siap dalam 30 detik.');
    await sleep(500);
  }
  const address = docker('port', id, '5432/tcp').split('\n')[0];
  // -p=1: role marketing_app berlaku se-cluster, sehingga package tidak boleh migrasi bersamaan.
  ({ status } = spawnSync('go', ['test', '-race', '-count=1', '-p=1', ...process.argv.slice(2), './...'], {
    cwd: new URL('../apps/api/', import.meta.url),
    stdio: 'inherit',
    env: {
      ...process.env,
      TEST_DATABASE_URL: `postgres://postgres:${password}@${address}/postgres?sslmode=disable`,
    },
  }));
} catch (error) {
  console.error('FAIL: ' + error.message);
  console.error('Pastikan Docker berjalan.');
} finally {
  if (id) docker('rm', '-f', id);
}
process.exit(status ?? 1);
