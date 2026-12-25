// Prints the machine's 1-minute load average and its core count, as
// "<load> <cores>". The count is cpus().length, not availableParallelism(): the
// load average covers the whole machine, so the count must too, while
// availableParallelism() can be limited to one process.
//
// Usage: node script/lib/machine-load.ts

import { cpus, loadavg } from "node:os";

console.log(`${loadavg()[0]} ${cpus().length}`);
