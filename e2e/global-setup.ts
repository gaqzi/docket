// Builds the docket binary once for the whole run and hands its path to the
// specs through DOCKET_BINARY; the returned teardown removes it.

import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const root = resolve(__dirname, "..");

export default function globalSetup(): () => void {
  if (!existsSync(join(root, "web", "app.js"))) {
    throw new Error(
      "web/app.js is missing: build the page first (script/test does)",
    );
  }

  const dir = mkdtempSync(join(tmpdir(), "docket-bin-"));
  try {
    const binary = join(dir, "docket");
    execFileSync("go", ["build", "-o", binary, "./cmd/docket"], { cwd: root });
    process.env.DOCKET_BINARY = binary;
  } catch (err) {
    rmSync(dir, { recursive: true, force: true });
    throw err;
  }

  return () => rmSync(dir, { recursive: true, force: true });
}
