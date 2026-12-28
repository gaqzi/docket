// A newer build of docket, for the specs that restart into one.

import { execFile } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { promisify } from "node:util";

const root = resolve(__dirname, "..", "..");

// A docket binary, built in dir, that differs from global-setup's only in its
// stylesheet, which has one more rule at its end. The overlay swaps the file in
// web/style that is joined last, which go:embed reads.
export async function buildRestyled(dir: string): Promise<string> {
  const original = join(root, "web", "style", "Kit", "code.css");
  const style = join(dir, "code.css");
  writeFileSync(style, `${readFileSync(original, "utf8")}\nh1 { letter-spacing: 7px !important; }\n`);
  const overlay = join(dir, "overlay.json");
  writeFileSync(overlay, JSON.stringify({ Replace: { [original]: style } }));
  const binary = join(dir, "docket");
  await promisify(execFile)("go", ["build", "-overlay", overlay, "-o", binary, "./cmd/docket"], { cwd: root });
  return binary;
}
