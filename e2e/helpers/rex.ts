// The stand-in rex, which startServer gives docket and specs may give it
// themselves: putting it in place, and what it was asked for.

import { existsSync, mkdirSync, readFileSync, symlinkSync } from "node:fs";
import { join } from "node:path";
import script from "./rex-script.cjs";

// Puts the stand-in rex into the directory rexDir, which it then reads and
// writes, and returns the path to give docket as -rex.
// A symlink, as a script written and then run could still be open for writing.
export function rexStandIn(rexDir: string): string {
  mkdirSync(rexDir, { recursive: true });
  const rex = join(rexDir, "rex");
  symlinkSync(script, rex);
  return rex;
}

// The arguments of each call of the stand-in rex, which records them in its
// own directory, rexDir.
export const rexCalls = (rexDir: string): string[][] => {
  const calls = join(rexDir, "calls");
  return existsSync(calls)
    ? readFileSync(calls, "utf8")
        .split("\x1e")
        .filter((call) => call !== "")
        .map((call) => call.split("\x1f").slice(0, -1))
    : [];
};
