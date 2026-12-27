// Summarises go test's output as script/test's go test lines.
//
// Usage: node script/lib/go-summary.ts <elapsed ms> <go test exit status> <load> <cores>
//
// go test's output is read from stdin. The first line is the step's time, the
// elapsed ms rounded to the nearest 0.1 s. A step over 15 s adds an
// over-budget line naming the three slowest packages, longest first, ties by
// import path. A package go test printed no time for, such as a cached one, is
// not named.
//
// <load> and <cores> are the 1-minute load average, read as the go test step
// started, and the machine's core count; either one not a number above 0 means
// the load could not be read. The machine is busy when the load, rounded to
// 0.1, is at least <cores>. A step over 30 s only warns when go test's exit
// status is 0 and the machine is busy. The over-budget line of a step over 30 s
// ends with a load that was read, rounded to 0.1, and whether it is above, equal
// to or below <cores>.
//
// Prints the lines and exits 0 when the go test step is ok, 1 when it FAILED:
// go test's exit status is not 0, or the step is over 30 s on a machine that is
// not busy.

import { readFileSync } from "node:fs";
import { isBusy, loadEnding, type Machine, machineFrom } from "./busy.ts";
import { seconds } from "./seconds.ts";

const budgetSeconds = 15;
const failingSeconds = 30;
const slowestNamed = 3;

// A package's result line with its time, such as "ok  \tdocket/script\t3.000s".
const timedPackage = /^(?:ok  |FAIL)\t(\S+)\t(\d+(?:\.\d+)?)s\b/;

type Package = { path: string; ms: number };

export type Summary = {
  lines: string[];
  exitStatus: 0 | 1;
};

export function summarise(output: string, elapsedMs: number, goStatus: number, machine?: Machine): Summary {
  // The budgets are compared with the time as shown.
  const shown = seconds(elapsedMs);
  const overFailing = Number(shown) > failingSeconds;
  const ok = goStatus === 0 && (!overFailing || isBusy(machine));
  const lines = [`go test: ${ok ? "ok" : "FAILED"} (${shown} s)`];
  if (Number(shown) > budgetSeconds) {
    const limit = overFailing ? failingSeconds : budgetSeconds;
    const ending = overFailing ? loadEnding(machine, ok) : "";
    lines.push(`go test: over budget (${shown} s > ${limit} s); slowest: ${slowest(timedPackages(output))}${ending}`);
  }
  return { lines, exitStatus: ok ? 0 : 1 };
}

function timedPackages(output: string): Package[] {
  return output.split("\n").flatMap((line) => {
    const match = timedPackage.exec(line);
    return match ? [{ path: match[1], ms: Number(match[2]) * 1000 }] : [];
  });
}

function slowest(packages: Package[]): string {
  return packages
    .toSorted((a, b) => b.ms - a.ms || a.path.localeCompare(b.path))
    .slice(0, slowestNamed)
    .map((pkg) => `${pkg.path} ${seconds(pkg.ms)} s`)
    .join(", ");
}

function main([elapsedMs, goStatus, load, cores]: string[]): void {
  const summary = summarise(readFileSync(0, "utf8"), Number(elapsedMs), Number(goStatus), machineFrom(load, cores));
  console.log(summary.lines.join("\n"));
  process.exitCode = summary.exitStatus;
}

if (import.meta.main) {
  main(process.argv.slice(2));
}
