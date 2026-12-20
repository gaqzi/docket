// Browser tests of startServer itself: a docket that cannot start, a docket
// that never prints its address, and two servers started at once. What the
// address line looks like is a Go unit test; this stays three tests.

import { test, expect } from "@playwright/test";
import { chmodSync, existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { startServer } from "./server";

// Runs body with TMPDIR pointing at a directory this test owns, so the
// server's temp directory is the only entry that appears in it. Tests in one
// file run one after another in a worker, so the env var is not shared.
async function withOwnTmp(body: (own: string) => Promise<void>) {
  const own = mkdtempSync(join(tmpdir(), "docket-e2e-start-"));
  const before = process.env.TMPDIR;
  process.env.TMPDIR = own;
  try {
    await body(own);
  } finally {
    if (before === undefined) delete process.env.TMPDIR;
    else process.env.TMPDIR = before;
  }
  rmSync(own, { recursive: true, force: true });
}

function running(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

test("a docket that cannot start fails the start with its own error", async () => {
  await withOwnTmp(async (own) => {
    const failure = await startServer(["-listen", "203.0.113.9"]).then(
      () => "",
      (err: Error) => err.message,
    );

    expect(failure).toContain("docket exited before it printed its address");
    expect(failure).toContain("cannot listen on 203.0.113.9:0");
    expect(readdirSync(own), "the server's temp directory is removed").toEqual([]);
  });
});

test("a docket that never prints its address fails the start after 10 seconds", async () => {
  test.setTimeout(30_000);
  const own = mkdtempSync(join(tmpdir(), "docket-e2e-stub-"));
  const pidFile = join(own, "pid");
  const stub = join(own, "docket-stub");
  writeFileSync(stub, `#!/bin/sh\necho $$ > '${pidFile}'\nexec sleep 60\n`);
  chmodSync(stub, 0o755);
  const binary = process.env.DOCKET_BINARY;
  process.env.DOCKET_BINARY = stub;
  try {
    await withOwnTmp(async (tmp) => {
      const startedAt = Date.now();
      const failure = await startServer().then(
        () => "",
        (err: Error) => err.message,
      );

      const waited = Date.now() - startedAt;

      expect(failure).toContain("docket did not print its address within 10s");
      expect(waited, "the start waited out the 10 s window before failing").toBeGreaterThanOrEqual(9500);
      expect(readdirSync(tmp), "the server's temp directory is removed").toEqual([]);
    });
    expect(existsSync(pidFile), "the stub started").toBe(true);
    const pid = Number(readFileSync(pidFile, "utf8").trim());
    await expect
      .poll(() => running(pid), { message: "the stub is no longer running" })
      .toBe(false);
  } finally {
    if (binary === undefined) delete process.env.DOCKET_BINARY;
    else process.env.DOCKET_BINARY = binary;
    rmSync(own, { recursive: true, force: true });
  }
});

test("two servers started at once get different addresses and both answer", async () => {
  const [one, two] = await Promise.all([startServer(), startServer()]);
  try {
    const answers = await Promise.all([
      fetch(`${one.url}/api/board`),
      fetch(`${two.url}/api/board`),
    ]);

    expect(one.url).not.toBe(two.url);
    expect(answers.map((a) => a.status)).toEqual([200, 200]);
  } finally {
    one.stop();
    two.stop();
  }
});
