// Node tests of startServer, run without a browser. Two failure paths run
// against a shell script standing in for docket (reached through
// DOCKET_BINARY): a docket that never prints its address, and one that exits
// with an error. The success paths run against the real docket, built once
// in a before hook: a record written after the start is on the first board,
// and two servers started at once get different addresses and both answer.
// The address line's format, the -listen flag and the localhost and tailnet
// defaults are in the Go tests of server; every browser test reaches a server
// started with -listen 127.0.0.1.
// The retries of a restart and of a listener's re-listen, each up to 10 tries,
// run against a stand-in docket and against a port the system gave to another
// listener of the test.
// Each server's watcher, the process that ends the server when the process
// that started it is gone, is tested against stand-ins too: a separate Node
// process calls startServer and is killed, and the test's own starts are
// watched through child_process.spawn.
// Which rex docket is given, the stand-in unless the caller names one, is read
// from the arguments of a stand-in docket.

import { after, before, mock, test } from "node:test";
import assert from "node:assert/strict";
import childProcess, { execFileSync, spawn, type ChildProcess } from "node:child_process";
import { once } from "node:events";
import { chmodSync, closeSync, existsSync, mkdirSync, mkdtempSync, openSync, readFileSync, readdirSync, readlinkSync, rmSync, writeFileSync } from "node:fs";
import { createServer as createHttpServer } from "node:http";
import { syncBuiltinESMExports } from "node:module";
import { createServer, type AddressInfo, type Server as Listener } from "node:net";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { listenRetried, restartServer, startServer } from "./docket.ts";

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

// Polls until done holds, and says whether it did within ms.
async function within(done: () => boolean, ms = 5000): Promise<boolean> {
  const deadline = Date.now() + ms;
  while (!done() && Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 50));
  }
  return done();
}

const goneWithin5s = (pid: number) => within(() => !running(pid));

// Runs body while recording what is spawned, by the test or by startServer.
// A watcher is every spawned process that is not the docket binary. Whatever
// is still running afterwards is killed.
async function recordingSpawns(body: (watcherPids: () => number[]) => Promise<void>) {
  const original = childProcess.spawn;
  const spawned: { command: string; child: ChildProcess }[] = [];
  mock.method(childProcess, "spawn", (...args: Parameters<typeof spawn>) => {
    const child = original(...args);
    spawned.push({ command: args[0], child });
    return child;
  });
  syncBuiltinESMExports();
  try {
    await body(() =>
      spawned.filter((s) => s.command !== process.env.DOCKET_BINARY).map((s) => s.child.pid ?? 0),
    );
  } finally {
    mock.restoreAll();
    syncBuiltinESMExports();
    for (const s of spawned) s.child.kill("SIGKILL");
  }
}

async function failureOf(start: Promise<unknown>): Promise<string> {
  return start.then(
    () => "",
    (err: Error) => err.message,
  );
}

test("a docket that never prints its address fails the start after the given wait and leaves no watcher", async () => {
  await withStandIn("exec sleep 60", async (own, pidFile) => {
    await recordingSpawns(async (watcherPids) => {
      const startedAt = Date.now();
      const failure = await failureOf(startServer([], undefined, {}, 100));
      const waited = Date.now() - startedAt;

      assert.equal(failure, "docket did not print its address within 100ms");
      assert.ok(waited < 5000, `the start did not wait out the default 10 s (waited ${waited} ms)`);
      // The start kills the stand-in at 100 ms, maybe before sh wrote its pid;
      // with no pid file it was killed before it ran, so it is not running.
      const pid = existsSync(pidFile) ? Number(readFileSync(pidFile, "utf8").trim()) : 0;
      if (pid > 0) {
        assert.equal(await goneWithin5s(pid), true, "the stand-in is no longer running");
      }
      assert.deepEqual(readdirSync(own), [], "the server's temp directory is removed");
      assert.equal(watcherPids().length, 1, "the start had a watcher");
      assert.equal(await goneWithin5s(watcherPids()[0]), true, "the watcher is no longer running");
    });
  });
});

test("a docket that cannot start fails the start with its own error and leaves no watcher", async () => {
  await withStandIn(
    "echo 'cannot listen on 203.0.113.9:0' >&2\nexit 1",
    async (own) => {
      await recordingSpawns(async (watcherPids) => {
        const failure = await failureOf(startServer(["-listen", "203.0.113.9"]));

        assert.match(failure, /docket exited before it printed its address/);
        assert.match(failure, /cannot listen on 203\.0\.113\.9:0/);
        assert.deepEqual(readdirSync(own), [], "the server's temp directory is removed");
        assert.equal(watcherPids().length, 1, "the start had a watcher");
        assert.equal(await goneWithin5s(watcherPids()[0]), true, "the watcher is no longer running");
      });
    },
  );
});

// Runs body with a stand-in docket that startServer succeeds with: it prints
// the address of a server this test answers on, runs prelude, and sleeps.
// serverPids gives the pid of every stand-in run so far, in order; those still
// running afterwards are killed.
async function withServingStandIn(
  prelude: string,
  body: (stubDir: string, serverPids: () => number[]) => Promise<void>,
) {
  const answering = createHttpServer((_, res) => res.end());
  const url = `http://127.0.0.1:${await onSystemPort(answering)}`;
  try {
    await withStandIn(
      `echo $$ >> "$(dirname "$0")/pids"
${prelude}
echo 'docket on ${url}/' >&2
exec sleep 60`,
      async (_, pidFile) => {
        const stubDir = dirname(pidFile);
        const pids = join(stubDir, "pids");
        // sh creates pids before it writes to it, and an empty read gives pid 0,
        // which signals this process's whole group.
        const serverPids = () =>
          existsSync(pids)
            ? readFileSync(pids, "utf8").trim().split("\n").map(Number).filter((pid) => pid > 0)
            : [];
        try {
          await body(stubDir, serverPids);
        } finally {
          for (const pid of serverPids().filter(running)) process.kill(pid, "SIGKILL");
        }
      },
    );
  } finally {
    answering.closeAllConnections();
    answering.close();
  }
}

const exited = (child: ChildProcess) => child.exitCode !== null || child.signalCode !== null;

// Runs body with a Node process of its own, in its own process group, that has
// imported startServer and then runs script. started() waits until the script
// has called ready().
async function withNodeProcess(
  stubDir: string,
  script: string,
  body: (node: ChildProcess, started: () => Promise<void>) => Promise<void>,
) {
  const serverModule = pathToFileURL(join(import.meta.dirname, "docket.ts")).href;
  const readyFile = join(stubDir, "ready");
  const errorsFile = join(stubDir, "node-stderr");
  // A file, not a pipe: a server left running could hold a pipe open.
  const errors = openSync(errorsFile, "w");
  const node = spawn(
    process.execPath,
    [
      "--input-type=module",
      "-e",
      `import { renameSync, writeFileSync } from "node:fs";
import { startServer } from ${JSON.stringify(serverModule)};
const ready = () => {
  writeFileSync(${JSON.stringify(`${readyFile}.tmp`)}, "");
  renameSync(${JSON.stringify(`${readyFile}.tmp`)}, ${JSON.stringify(readyFile)});
};
${script}`,
    ],
    { detached: true, stdio: ["ignore", "ignore", errors] },
  );
  closeSync(errors);
  try {
    await body(node, async () => {
      await within(() => existsSync(readyFile) || exited(node), 15_000);
      assert.ok(existsSync(readyFile), `the Node process got its server:\n${readFileSync(errorsFile, "utf8")}`);
    });
  } finally {
    node.kill("SIGKILL");
  }
}

test("a killed Node process takes its servers along", async () => {
  // The second server ignores SIGTERM, so it stays: had it inherited the pipe
  // of the first one's watcher, the first would stay too.
  await withServingStandIn(`[ -z "$DEAF" ] || trap '' TERM`, async (stubDir, serverPids) => {
    await withNodeProcess(
      stubDir,
      `await startServer();
await startServer([], undefined, { DEAF: "1" });
ready();`,
      async (node, started) => {
        await started();
        const [first] = serverPids();

        node.kill("SIGKILL");

        assert.equal(await goneWithin5s(first), true, "the server is gone");
      },
    );
  });
});

test("a signal to the process group of a Node process still ends its server, which ignores it", async () => {
  await withServingStandIn("trap '' INT", async (stubDir, serverPids) => {
    await withNodeProcess(stubDir, "await startServer();\nready();", async (node, started) => {
      await started();
      const [server] = serverPids();

      process.kill(-node.pid!, "SIGINT");

      await within(() => exited(node));
      assert.equal(node.signalCode, "SIGINT", "the signal ended the Node process");
      assert.equal(await goneWithin5s(server), true, "the server is gone");
    });
  });
});

test("a Node process that stopped its server and has nothing left to do exits by itself", async () => {
  await withServingStandIn("", async (stubDir) => {
    await withNodeProcess(stubDir, "(await startServer()).stop();\nready();", async (node, started) => {
      await started();

      await within(() => exited(node), 10_000);

      assert.deepEqual([node.exitCode, node.signalCode], [0, null]);
    });
  });
});

test("a stopped server's process and its watcher are both gone", async () => {
  await withServingStandIn("", async (_, serverPids) => {
    await recordingSpawns(async (watcherPids) => {
      const server = await startServer();
      assert.deepEqual(watcherPids().map(running), [true], "the server has one running watcher");

      server.stop();

      assert.equal(await goneWithin5s(serverPids()[0]), true, "the server is gone");
      assert.equal(await goneWithin5s(watcherPids()[0]), true, "the watcher is gone");
    });
  });
});

test("a server that exits by itself ends its watcher", async () => {
  await withServingStandIn("", async (_, serverPids) => {
    await recordingSpawns(async (watcherPids) => {
      const server = await startServer();
      try {
        assert.deepEqual(watcherPids().map(running), [true], "the server has one running watcher");

        process.kill(serverPids()[0], "SIGKILL");

        assert.equal(await goneWithin5s(watcherPids()[0]), true, "the watcher is gone");
      } finally {
        server.stop();
      }
    });
  });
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
  const root = resolve(import.meta.dirname, "..", "..");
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

    const board = (await (await fetch(`${own.url}/api/snapshot`)).json()) as { units?: { unit: string }[] };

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
    const answers = await Promise.all(servers.map((s) => fetch(`${s.url}/api/snapshot`)));

    assert.notEqual(servers[0].url, servers[1].url);
    assert.deepEqual(answers.map((a) => a.status), [200, 200]);
  } finally {
    for (const s of servers) s.stop();
    if (binary === undefined) delete process.env.DOCKET_BINARY;
    else process.env.DOCKET_BINARY = binary;
  }
});

// Starts a stand-in docket with args and gives body the server and the -rex
// docket ends up with, the last one in its arguments.
async function withStartedRex(
  args: string[],
  body: (server: Awaited<ReturnType<typeof startServer>>, rex: string | undefined) => void,
) {
  await withServingStandIn(`printf '%s\\n' "$@" > "$(dirname "$0")/args"`, async (stubDir) => {
    const server = await startServer(args);
    try {
      const given = readFileSync(join(stubDir, "args"), "utf8").split("\n");
      const at = given.lastIndexOf("-rex");
      body(server, at < 0 ? undefined : given[at + 1]);
    } finally {
      server.stop();
    }
  });
}

test("a start that names no rex gives docket the stand-in rex, in the server's own directory", async () => {
  await withStartedRex([], (server, rex) => {
    const linksTo = rex !== undefined && existsSync(rex) ? readlinkSync(rex) : undefined;

    assert.deepEqual(
      { rex, linksTo },
      {
        rex: join(server.dir, "rex"),
        linksTo: resolve(import.meta.dirname, "..", "..", "internal", "server", "testdata", "rex"),
      },
    );
  });
});

test("a start that names its own rex leaves docket with that one", async () => {
  await withStartedRex(["-rex", "/own/rex"], (_, rex) => {
    assert.equal(rex, "/own/rex");
  });
});
