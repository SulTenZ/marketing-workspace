import { execFileSync, spawnSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { setTimeout as sleep } from 'node:timers/promises';

const image =
  'postgres:17-alpine@sha256:84962f84a57fd2e6333de040999ad81cb6497e10bbf428579955fec06c5db325';
const docker = (args, input) => execFileSync('docker', args, { encoding: 'utf8', input }).trim();

// PostgreSQL sekali pakai: port loopback acak, data di memori, container selalu dihapus.
export async function withPostgres(use) {
  const password = randomUUID();
  let id;
  try {
    id = docker([
      'run', '-d', '--rm', '-p', '127.0.0.1::5432', '--tmpfs', '/var/lib/postgresql/data',
      '-e', `POSTGRES_PASSWORD=${password}`, image,
    ]);
    // -h memaksa TCP: server sementara saat inisialisasi hanya membuka unix socket.
    const ready = () =>
      spawnSync('docker', ['exec', id, 'pg_isready', '-q', '-h', '127.0.0.1']).status === 0;
    for (let tries = 0; !ready(); tries++) {
      if (tries === 60) throw new Error('PostgreSQL tidak siap dalam 30 detik.');
      await sleep(500);
    }
    const address = docker(['port', id, '5432/tcp']).split('\n')[0];
    return await use({
      url: (user = 'postgres', secret = password) =>
        `postgres://${user}:${secret}@${address}/postgres?sslmode=disable`,
      sql: (text) =>
        docker(['exec', '-i', id, 'psql', '-U', 'postgres', '-qv', 'ON_ERROR_STOP=1'], text),
    });
  } catch (error) {
    console.error('FAIL: ' + error.message);
    console.error('Pastikan Docker berjalan.');
    return 1;
  } finally {
    if (id) docker(['rm', '-f', id]);
  }
}
