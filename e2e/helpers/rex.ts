// The stand-in rex, for the specs that run docket with -rex.

import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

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
