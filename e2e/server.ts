// Starts a docket server from the binary global-setup built, on the port it
// picks or is given, with its own log in its own temp directory.

import { expect } from "@playwright/test";
import { ChildProcess, spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import type { Server as Listener, Socket } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";

export type Server = {
  url: string;
  dir: string;
  sessions: string;
  log: string;
  stop: () => void;
};

// Resolves with the address docket prints on stderr as
// "docket on http://<addr>/". Rejects if the child closes first (after its
// stderr is drained), naming what it printed, or after timeoutMs.
function addressOf(child: ChildProcess, timeoutMs: number): Promise<string> {
  return new Promise((done, fail) => {
    let printed = "";
    const timer = setTimeout(
      () =>
        fail(
          new Error(`docket did not print its address within ${timeoutMs}ms`),
        ),
      timeoutMs,
    );
    child.stderr?.on("data", (chunk: Buffer) => {
      process.stderr.write(chunk);
      printed += chunk.toString();
      const found = printed.match(/docket on (http:\/\/\S+?)\/?\s*$/m);
      if (found) {
        clearTimeout(timer);
        done(found[1]);
      }
    });
    child.once("close", () => {
      clearTimeout(timer);
      fail(
        new Error(`docket exited before it printed its address:\n${printed}`),
      );
    });
  });
}

// Spawns a process that sends child SIGTERM once the pipe to its stdin closes,
// as it does when this process is gone, however it ended. It is detached, so a
// signal to this process's group does not end it first. Kill it before child is
// stopped, so that it never signals a pid that was given out again.
function watch(child: ChildProcess): ChildProcess | undefined {
  if (child.pid === undefined) return undefined;
  const watcher = spawn(
    "sh",
    ["-c", 'while read -r _; do :; done; kill "$1"', "sh", String(child.pid)],
    { detached: true, stdio: ["pipe", "ignore", "ignore"] },
  );
  watcher.unref();
  (watcher.stdin as Socket).unref();
  return watcher;
}

// The server ends with the process that started it.
// Each server gets its own empty sessions directory (-sessions), so the real
// ~/.claude/sessions never leaks in; args may override it.
// args are extra flags for docket; -listen 127.0.0.1 is passed unless args has -listen, and -port 0 unless args has -port; log overrides the default <dir>/log.jsonl; env is added to the server's environment; addressTimeoutMs is how long to wait for the address it prints; binary is another docket build than global-setup's.
export async function startServer(
  args: string[] = [],
  log?: string,
  env: NodeJS.ProcessEnv = {},
  addressTimeoutMs = 10_000,
  binary = process.env.DOCKET_BINARY,
): Promise<Server> {
  if (!binary)
    throw new Error("DOCKET_BINARY is unset: global-setup did not run");

  const dir = mkdtempSync(join(tmpdir(), "docket-e2e-"));
  const logPath = log ?? join(dir, "log.jsonl");
  const sessions = join(dir, "sessions");
  mkdirSync(sessions);
  const listenArgs = args.includes("-listen") ? [] : ["-listen", "127.0.0.1"];
  const portArgs = args.includes("-port") ? [] : ["-port", "0"];
  const child: ChildProcess = spawn(
    binary,
    [
      "-sessions",
      sessions,
      ...listenArgs,
      ...args,
      ...portArgs,
      "-log",
      logPath,
    ],
    { stdio: ["inherit", "inherit", "pipe"], env: { ...process.env, ...env } },
  );
  const watcher = watch(child);
  const endWatcher = () => watcher?.kill("SIGKILL");
  child.once("exit", endWatcher);
  const stop = () => {
    endWatcher();
    child.kill();
    // The stopping server may still write into the folder, so removing it is
    // tried again.
    rmSync(dir, {
      recursive: true,
      force: true,
      maxRetries: 10,
      retryDelay: 100,
    });
  };

  let url: string;
  try {
    url = await addressOf(child, addressTimeoutMs);
    // Polls /app.js, not /api/board: a board request runs a unit scan
    // and caches it for unitsMaxAge, so a test's first board would miss
    // records written after the start.
    await expect
      .poll(
        async () => {
          try {
            return (await fetch(`${url}/app.js`)).status;
          } catch {
            return 0;
          }
        },
        { message: "the docket server should answer on its port" },
      )
      .toBe(200);
  } catch (err) {
    stop();
    throw err;
  }
  return { url, dir, sessions, log: logPath, stop };
}

// Opening a port by its number again can fail for a while: something else may
// hold it. So each such open is tried up to 10 times, and fails with the last
// try's error.
async function retried<T>(attempt: () => Promise<T>): Promise<T> {
  for (let left = 10; ; left--) {
    try {
      return await attempt();
    } catch (err) {
      if (left === 1) throw err;
    }
    await new Promise((r) => setTimeout(r, 200));
  }
}

// Starts docket again on the port of url, the address a stopped server had, for
// a page still open on it. args, log and binary are startServer's.
export function restartServer(
  url: string,
  args: string[] = [],
  log?: string,
  binary?: string,
): Promise<Server> {
  const { port } = new URL(url);
  return retried(() =>
    startServer([...args, "-port", port], log, {}, undefined, binary),
  );
}

// Opens listener on 127.0.0.1 at port.
export function listenRetried(listener: Listener, port: number): Promise<void> {
  return retried(
    () =>
      new Promise<void>((done, fail) => {
        const settle = (err?: Error) => {
          listener.off("error", settle).off("listening", settle);
          if (err) fail(err);
          else done();
        };
        listener.once("error", settle).once("listening", settle);
        listener.listen(port, "127.0.0.1");
      }),
  );
}
