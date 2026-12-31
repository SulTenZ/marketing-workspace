import { spawn, spawnSync } from 'node:child_process';
import { argon2Sync, randomBytes } from 'node:crypto';
import { once } from 'node:events';
import { fileURLToPath } from 'node:url';
import { setTimeout as sleep } from 'node:timers/promises';
import { withPostgres } from './postgres.mjs';

// Menjalankan web + API + PostgreSQL sekali pakai dengan akun contoh. Semua data hilang
// saat berhenti. --e2e memakai build production dan menjalankan Playwright.
const e2e = process.argv.includes('--e2e');
const [webPort, apiPort, drivePort] = e2e ? [15173, 18080, 19000] : [5173, 8080, 9000];
const origin = `http://127.0.0.1:${webPort}`;
const apiOrigin = `http://127.0.0.1:${apiPort}`;
const driveOrigin = `http://127.0.0.1:${drivePort}`;
const password = 'contoh frasa sandi';
const web = fileURLToPath(new URL('../apps/web/', import.meta.url));
const api = fileURLToPath(new URL('../apps/api/', import.meta.url));
const binary = fileURLToPath(new URL('../.cache/local-api', import.meta.url));
const driveBinary = fileURLToPath(new URL('../.cache/local-drive', import.meta.url));

const children = [];
function start(command, args, cwd, env) {
  const child = spawn(command, args, {
    cwd,
    env: { ...process.env, ...env },
    stdio: ['ignore', e2e ? 'ignore' : 'inherit', 'inherit'],
  });
  children.push(child);
  return child;
}
function must(command, args, cwd, env) {
  const { status } = spawnSync(command, args, {
    cwd,
    env: { ...process.env, ...env },
    stdio: ['ignore', 'ignore', 'inherit'],
  });
  if (status !== 0) throw new Error(`${command} ${args.join(' ')} gagal`);
}
async function reachable(url) {
  for (let tries = 0; tries < 60; tries++) {
    if (children.some((child) => child.exitCode !== null)) throw new Error('Server berhenti sendiri.');
    if (await fetch(url).then((r) => r.ok, () => false)) return;
    await sleep(500);
  }
  throw new Error(`${url} tidak merespons.`);
}
function hash() {
  const nonce = randomBytes(16);
  const key = argon2Sync('argon2id', {
    message: password, nonce, parallelism: 1, tagLength: 32, memory: 19456, passes: 2,
  });
  const encode = (value) => value.toString('base64').replaceAll('=', '');
  return `$argon2id$v=19$m=19456,t=2,p=1$${encode(nonce)}$${encode(key)}`;
}

const interrupted = new Promise((resolve) => {
  for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => resolve(130));
});

const status = await withPostgres(async ({ url, sql }) => {
  try {
    must('go', ['run', './cmd/migrate', 'up'], api, { DATABASE_DIRECT_URL: url() });
    const login = randomBytes(16).toString('hex');
    sql(`
      CREATE ROLE app_local LOGIN PASSWORD '${login}' IN ROLE marketing_app;
      INSERT INTO users (id, username, display_name, password_hash, role, must_change_password) VALUES
        (gen_random_uuid(), 'supervisor', 'Supervisor Contoh', '${hash()}', 'supervisor', false),
        (gen_random_uuid(), 'staff', 'Staff Contoh', '${hash()}', 'staff', false);`);
    must('go', ['build', '-o', binary, './cmd/server'], api);
    must('go', ['build', '-o', driveBinary, './cmd/fakedrive'], api);
    start(driveBinary, ['-addr', `127.0.0.1:${drivePort}`], api);
    const secret = () => randomBytes(32).toString('hex');
    const PROXY_SECRET = secret();
    start(binary, [], api, {
      APP_ENV: 'development', APP_ORIGIN: origin, HTTP_ADDR: `127.0.0.1:${apiPort}`,
      DATABASE_URL: url('app_local', login), CSRF_SECRET: secret(), RATE_LIMIT_SECRET: secret(),
      IDEMPOTENCY_SECRET: secret(), PROXY_SECRET, PUSH_ENABLED: 'false', CRON_ENABLED: 'false',
      // Nilai tetap milik Drive tiruan (drivetest), bukan rahasia.
      DRIVE_CLIENT_ID: 'klien', DRIVE_CLIENT_SECRET: 'rahasia-klien', DRIVE_REFRESH_TOKEN: 'rahasia-refresh',
      DRIVE_FOLDER_ID: 'folder', DRIVE_BASE_URL: driveOrigin,
    });
    if (e2e) must('pnpm', ['build'], web, { UPLOAD_ORIGIN: driveOrigin });
    // exec langsung agar sinyal berhenti sampai ke Vite, bukan ke pnpm.
    start(process.execPath, ['node_modules/vite/bin/vite.js', ...(e2e ? ['preview'] : []),
      '--host', '127.0.0.1', '--port', String(webPort), '--strictPort'], web, { API_ORIGIN: apiOrigin, PROXY_SECRET, UPLOAD_ORIGIN: driveOrigin });
    await Promise.all([reachable(origin), reachable(`${apiOrigin}/healthz`)]);
    if (!e2e) {
      console.log(`\nBuka ${origin}\nAkun contoh: supervisor atau staff, password: ${password}\nCtrl-C untuk berhenti.\n`);
      return await interrupted;
    }
    const tests = spawn('pnpm', ['exec', 'playwright', 'test', ...process.argv.slice(3)], {
      cwd: web, stdio: 'inherit', env: { ...process.env, E2E_ORIGIN: origin, E2E_PASSWORD: password },
    });
    const [code] = await Promise.race([once(tests, 'exit'), interrupted.then((c) => [c])]);
    return code ?? 1;
  } finally {
    for (const child of children) child.kill();
  }
});
process.exit(status);
