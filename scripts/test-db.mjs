import { spawnSync } from 'node:child_process';
import { withPostgres } from './postgres.mjs';

process.exit(
  await withPostgres(({ url }) => {
    // -p=1: role marketing_app berlaku se-cluster, sehingga package tidak boleh migrasi bersamaan.
    const args = ['test', '-race', '-count=1', '-p=1', ...process.argv.slice(2), './...'];
    const { status } = spawnSync('go', args, {
      cwd: new URL('../apps/api/', import.meta.url),
      stdio: 'inherit',
      env: { ...process.env, TEST_DATABASE_URL: url() },
    });
    return status ?? 1;
  }),
);
