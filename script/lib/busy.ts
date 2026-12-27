// The rule for a busy machine, and how an over-budget line words the load, for
// script/test's summaries.
//
// The load is the 1-minute load average, read as the step started. The machine
// is busy when the load, rounded to 0.1, is at least its core count.

export type Machine = { load: number; cores: number };

// machineFrom returns undefined, a load that could not be read, when the load or
// the core count is not a number above 0.
export function machineFrom(loadArg?: string, coresArg?: string): Machine | undefined {
  const load = Number(loadArg);
  const cores = Number(coresArg);
  return load > 0 && cores > 0 ? { load, cores } : undefined;
}

// isBusy is false for a load that could not be read.
export function isBusy(machine?: Machine): boolean {
  return machine !== undefined && Number(shownLoad(machine.load)) >= machine.cores;
}

// loadEnding ends an over-budget line with the load, rounded to 0.1, and whether
// it is above, equal to or below the core count; ok says that the step did not
// fail. A load that could not be read gives no ending.
export function loadEnding(machine: Machine | undefined, ok: boolean): string {
  if (!machine) {
    return "";
  }
  const load = shownLoad(machine.load);
  const relation = Number(load) > machine.cores ? ">" : Number(load) < machine.cores ? "<" : "=";
  return `; ${ok ? "not failed: " : ""}load ${load} ${relation} ${machine.cores}, on a ${machine.cores} core machine`;
}

// shownLoad rounds the load to the nearest 0.1, a half upwards.
function shownLoad(load: number): string {
  return (Math.round(load * 10) / 10).toFixed(1);
}
