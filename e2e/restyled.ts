// A newer build of docket, for the specs that restart into one.

import { execFile } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { promisify } from "node:util";

const root = resolve(__dirname, "..");

// A docket binary, built in dir, that differs from global-setup's only in its
// style.css, which has one more rule. The overlay swaps the file that go:embed
// reads.
export async function buildRestyled(dir: string): Promise<string> {
  const original = join(root, "web", "style.css");
  const style = join(dir, "style.css");
  writeFileSync(style, `${readFileSync(original, "utf8")}\nh1 { letter-spacing: 7px !important; }\n`);
  const overlay = join(dir, "overlay.json");
  writeFileSync(overlay, JSON.stringify({ Replace: { [original]: style } }));
  const binary = join(dir, "docket");
  await promisify(execFile)("go", ["build", "-overlay", overlay, "-o", binary, "./cmd/docket"], { cwd: root });
  return binary;
}
