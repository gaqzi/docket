// Node tests of startServer's failure paths, against a shell script standing
// in for docket (reached through DOCKET_BINARY), so no Go binary and no
// browser is needed. The success path is exercised by every browser test and
// by the two-servers test in server-start.spec.ts; the address line's format
// is a Go unit test. Two tests: a docket that never prints its address, and
// one that exits with an error.

import { test } from "node:test";
import assert from "node:assert/strict";
import { chmodSync, existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { startServer } from "./server.ts";

// Runs body with DOCKET_BINARY set to a script with the given text and TMPDIR
// pointing at a directory this test owns, so the server's temp directory is
// the only entry that appears in it. Tests in one file run one after another.
async function withStandIn(
  script: string,
  body: (own: string, pidFile: string) => Promise<void>,
) {
  const stubDir = mkdtempSync(join(tmpdir(), "docket-e2e-stub-"));
  const own = mkdtempSync(join(tmpdir(), "docket-e2e-start-"));
  const pidFile = join(stubDir, "pid");
  const stub = join(stubDir, "docket-stub");
  writeFileSync(stub, `#!/bin/sh\necho $$ > '${pidFile}.tmp' && mv '${pidFile}.tmp' '${pidFile}'\n${script}\n`);
  chmodSync(stub, 0o755);
  const binary = process.env.DOCKET_BINARY;
  const tmp = process.env.TMPDIR;
  process.env.DOCKET_BINARY = stub;
  process.env.TMPDIR = own;
  try {
    await body(own, pidFile);
  } finally {
    if (binary === undefined) delete process.env.DOCKET_BINARY;
    else process.env.DOCKET_BINARY = binary;
    if (tmp === undefined) delete process.env.TMPDIR;
    else process.env.TMPDIR = tmp;
    rmSync(stubDir, { recursive: true, force: true });
    rmSync(own, { recursive: true, force: true });
  }
}

function running(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

async function failureOf(start: Promise<unknown>): Promise<string> {
  return start.then(
    () => "",
    (err: Error) => err.message,
  );
}

test("a docket that never prints its address fails the start after the given wait", async () => {
  await withStandIn("exec sleep 60", async (own, pidFile) => {
    const startedAt = Date.now();
    const failure = await failureOf(startServer([], undefined, {}, 100));
    const waited = Date.now() - startedAt;

    assert.equal(failure, "docket did not print its address within 100ms");
    assert.ok(waited < 5000, `the start did not wait out the default 10 s (waited ${waited} ms)`);
    // The start kills the stand-in at 100 ms, maybe before sh wrote its pid;
    // with no pid file it was killed before it ran, so it is not running.
    const pid = existsSync(pidFile) ? Number(readFileSync(pidFile, "utf8").trim()) : 0;
    if (pid > 0) {
      const deadline = Date.now() + 5000;
      while (running(pid) && Date.now() < deadline) {
        await new Promise((r) => setTimeout(r, 50));
      }
      assert.equal(running(pid), false, "the stand-in is no longer running");
    }
    assert.deepEqual(readdirSync(own), [], "the server's temp directory is removed");
  });
});

test("a docket that cannot start fails the start with its own error", async () => {
  await withStandIn(
    "echo 'cannot listen on 203.0.113.9:0' >&2\nexit 1",
    async (own) => {
      const failure = await failureOf(startServer(["-listen", "203.0.113.9"]));

      assert.match(failure, /docket exited before it printed its address/);
      assert.match(failure, /cannot listen on 203\.0\.113\.9:0/);
      assert.deepEqual(readdirSync(own), [], "the server's temp directory is removed");
    },
  );
});
