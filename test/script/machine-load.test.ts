// Test of the command that reads the load for script/test: it prints the
// 1-minute load average, then the core count. The real command runs with a
// preload that fixes what node:os answers, so the machine's load and cores are
// not read. test/script/test_test.go answers for this command with its stub node.

import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { join } from "node:path";

// Gives a load of 33.3 over 1 minute, 1 over 5 and 2 over 15, and 7 cores.
const fixedMachine = `
  import os from "node:os";
  import { syncBuiltinESMExports } from "node:module";
  os.loadavg = () => [33.3, 1, 2];
  os.cpus = () => Array(7).fill({});
  syncBuiltinESMExports();
`;

test("the command prints the 1-minute load average, then the core count", () => {
  const preload = `data:text/javascript,${encodeURIComponent(fixedMachine)}`;
  const command = join(import.meta.dirname, "../../script/lib/machine-load.ts");

  const run = spawnSync(process.execPath, ["--import", preload, command], { encoding: "utf8", timeout: 30_000 });

  assert.deepEqual({ stdout: run.stdout, status: run.status }, { stdout: "33.3 7\n", status: 0 });
});
