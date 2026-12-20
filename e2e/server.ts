// Starts a docket server from the binary global-setup built, on a free port,
// with its own log in its own temp directory.

import { expect } from "@playwright/test";
import { ChildProcess, spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";

export type Server = {
  url: string;
  dir: string;
  sessions: string;
  log: string;
  stop: () => void;
};

function freePort(): Promise<number> {
  return new Promise((done, fail) => {
    const probe = createServer();
    probe.once("error", fail);
    probe.listen(0, "127.0.0.1", () => {
      const { port } = probe.address() as { port: number };
      probe.close(() => done(port));
    });
  });
}

// Each server gets its own empty sessions directory (-sessions), so the real
// ~/.claude/sessions never leaks in; args may override it.
// args are extra flags for docket; -listen 127.0.0.1 is passed unless args has -listen; log overrides the default <dir>/log.jsonl; env is added to the server's environment.
export async function startServer(
  args: string[] = [],
  log?: string,
  env: NodeJS.ProcessEnv = {},
): Promise<Server> {
  const binary = process.env.DOCKET_BINARY;
  if (!binary)
    throw new Error("DOCKET_BINARY is unset: global-setup did not run");

  const dir = mkdtempSync(join(tmpdir(), "docket-e2e-"));
  const logPath = log ?? join(dir, "log.jsonl");
  const sessions = join(dir, "sessions");
  mkdirSync(sessions);
  const port = await freePort();
  const listenArgs = args.includes("-listen") ? [] : ["-listen", "127.0.0.1"];
  const url = `http://127.0.0.1:${port}`;
  const child: ChildProcess = spawn(
    binary,
    [
      "-sessions",
      sessions,
      ...listenArgs,
      ...args,
      "-port",
      String(port),
      "-log",
      logPath,
    ],
    { stdio: "inherit", env: { ...process.env, ...env } },
  );
  const stop = () => {
    child.kill();
    rmSync(dir, { recursive: true, force: true });
  };

  try {
    await expect
      .poll(
        async () => {
          try {
            return (await fetch(`${url}/api/board`)).status;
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
