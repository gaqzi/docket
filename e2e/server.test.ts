// Node tests of startServer, run without a browser. Two failure paths run
// against a shell script standing in for docket (reached through
// DOCKET_BINARY): a docket that never prints its address, and one that exits
// with an error. The success paths run against the real docket, built once
// in a before hook: a record written after the start is on the first board,
// and two servers started at once get different addresses and both answer.
// The address line's format, the -listen flag and the localhost and tailnet
// defaults are go tests (internal/listen's TestAddresses, cmd/docket's
// run_test.go); every browser test reaches a server started with
// -listen 127.0.0.1.
// The retries of a restart and of a listener's re-listen, each up to 10 tries,
// run against a stand-in docket and against a port the system gave to another
// listener of the test.

import { after, before, test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { once } from "node:events";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { createServer as createHttpServer } from "node:http";
import { createServer, type AddressInfo, type Server as Listener } from "node:net";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { listenRetried, restartServer, startServer } from "./server.ts";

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

// The head of a stand-in that counts its runs in the file "tries" beside it,
// with the number of this run in $n.
const counted = `tries="$(dirname "$0")/tries"
echo run >> "$tries"
n=$(($(wc -l < "$tries")))`;

const triesOf = (pidFile: string) => readFileSync(join(dirname(pidFile), "tries"), "utf8").trim().split("\n").length;

// Listens on a port the system picks.
async function onSystemPort(listener: Listener): Promise<number> {
  listener.listen(0, "127.0.0.1");
  await once(listener, "listening");
  return (listener.address() as AddressInfo).port;
}

test("a restart whose tenth try succeeds gives the server, started on the address's port", async () => {
  // Answers for the stand-in, which opens no port.
  const answering = createHttpServer((_, res) => res.end());
  const port = await onSystemPort(answering);
  const url = `http://127.0.0.1:${port}`;
  try {
    await withStandIn(
      `${counted}
[ "$n" -lt 10 ] && exit 1
echo "$@" > "$(dirname "$0")/args"
echo 'docket on ${url}/' >&2
exec sleep 60`,
      async (_, pidFile) => {
        const server = await restartServer(url);
        server.stop();

        assert.equal(server.url, url);
        assert.equal(triesOf(pidFile), 10);
        assert.match(readFileSync(join(dirname(pidFile), "args"), "utf8"), new RegExp(` -port ${port} `));
      },
    );
  } finally {
    answering.closeAllConnections();
    answering.close();
  }
});

test("a restart that fails 10 times fails with the last try's error and tries no 11th time", async () => {
  await withStandIn(
    `${counted}
echo "try $n cannot listen" >&2
exit 1`,
    async (own, pidFile) => {
      // The stand-in never listens, so the port is only text to it.
      const failure = await failureOf(restartServer("http://127.0.0.1:1"));

      assert.match(failure, /try 10 cannot listen/);
      assert.equal(triesOf(pidFile), 10);
      assert.deepEqual(readdirSync(own), [], "every try's temp directory is removed");
    },
  );
});

test("a listener whose port is freed after 3 refusals opens it", async () => {
  const holder = createServer();
  const port = await onSystemPort(holder);
  const listener = createServer();
  let refusals = 0;
  listener.on("error", () => {
    if (++refusals === 3) holder.close();
  });
  try {
    await listenRetried(listener, port);

    assert.equal((listener.address() as AddressInfo).port, port);
    // Not exactly 3: another process may be given the freed port before the next try.
    assert.ok(refusals >= 3, `the port was refused at least 3 times (refused ${refusals})`);
  } finally {
    holder.close();
    listener.close();
  }
});

test("a listener whose port stays taken fails after 10 tries with the refusal", async () => {
  const holder = createServer();
  const port = await onSystemPort(holder);
  const listener = createServer();
  let refusals = 0;
  listener.on("error", () => refusals++);
  try {
    await assert.rejects(listenRetried(listener, port), { code: "EADDRINUSE", port });

    assert.equal(refusals, 10);
  } finally {
    holder.close();
    listener.close();
  }
});

// The real docket, built once for the tests that need it.
let builtDir = "";
let builtBinary = "";
// Why the build failed, if it did: the test that needs the binary throws it,
// so the stand-in tests, which do not need it, still run.
let buildFailure: Error | undefined;

before(() => {
  const root = resolve(import.meta.dirname, "..");
  builtDir = mkdtempSync(join(tmpdir(), "docket-e2e-bin-"));
  builtBinary = join(builtDir, "docket");
  if (!existsSync(join(root, "web", "app.js"))) {
    buildFailure = new Error(
      "web/app.js is missing: build the page first (script/test does)",
    );
    return;
  }
  try {
    execFileSync("go", ["build", "-o", builtBinary, "./cmd/docket"], { cwd: root });
  } catch (err) {
    buildFailure = err as Error;
  }
});

after(() => {
  rmSync(builtDir, { recursive: true, force: true });
});

test("a record written after the start is on the first board", async () => {
  if (buildFailure) throw buildFailure;
  const binary = process.env.DOCKET_BINARY;
  process.env.DOCKET_BINARY = builtBinary;
  let own: Awaited<ReturnType<typeof startServer>> | undefined;
  try {
    own = await startServer();
    const cwd = join(own.dir, "p", "docket");
    writeFileSync(
      join(own.sessions, `${process.pid}.json`),
      JSON.stringify({ pid: process.pid, sessionId: "s-1a2b3c4d5e", name: "Docket dispatch", cwd }),
    );
    const records = join(cwd, ".dispatch/tree/work-status");
    mkdirSync(records, { recursive: true });
    writeFileSync(
      join(records, "dk-1"),
      [
        "version: 1",
        "project: /p/docket",
        "title: Style guide",
        "standing: working",
        "step: writing the view",
        "session: s-1a2b3c4d5e",
        `session pid: ${process.pid}`,
        "",
      ].join("\n"),
    );

    const board = (await (await fetch(`${own.url}/api/board`)).json()) as { units?: { unit: string }[] };

    assert.deepEqual(
      (board.units ?? []).map((u) => u.unit),
      ["dk-1"],
      "the first board read after the record was written lists dk-1",
    );
  } finally {
    own?.stop();
    if (binary === undefined) delete process.env.DOCKET_BINARY;
    else process.env.DOCKET_BINARY = binary;
  }
});

test("two servers started at once get different addresses and both answer", async () => {
  if (buildFailure) throw buildFailure;
  const binary = process.env.DOCKET_BINARY;
  process.env.DOCKET_BINARY = builtBinary;
  const started = await Promise.allSettled([startServer(), startServer()]);
  const servers = started.flatMap((s) => (s.status === "fulfilled" ? [s.value] : []));
  try {
    assert.deepEqual(
      started.map((s) => s.status),
      ["fulfilled", "fulfilled"],
      "both servers start",
    );
    const answers = await Promise.all(servers.map((s) => fetch(`${s.url}/api/board`)));

    assert.notEqual(servers[0].url, servers[1].url);
    assert.deepEqual(answers.map((a) => a.status), [200, 200]);
  } finally {
    for (const s of servers) s.stop();
    if (binary === undefined) delete process.env.DOCKET_BINARY;
    else process.env.DOCKET_BINARY = binary;
  }
});
