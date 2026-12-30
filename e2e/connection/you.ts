// What you see and do when docket cannot be reached, and what the page keeps
// for then: itself, and the loads in its connection record.

import { expect, type Page } from "@playwright/test";
import type { Device } from "../helpers/connection";
import { linesInLog, type Server } from "../helpers/docket";
import { pressSection } from "../helpers/screen";

const activeWorker = (page: Page) =>
  page.evaluate(async () => {
    const { installing, waiting, active } = await navigator.serviceWorker.ready;
    return { installing: !!installing, waiting: !!waiting, active: active?.state };
  });

// "Docket has been opened": loaded from docket, its service worker active. The
// owner is then left on the address given.
export async function openDocket({ page, proxy }: Device, address = "/") {
  await page.goto(`${proxy.url}/`);
  await expect
    // A busy machine can take well over 10 s to fetch and install the worker.
    .poll(async () => (await activeWorker(page)).active, { message: "docket's service worker should be active", timeout: 30_000 })
    .toBe("activated");
  if (address !== "/") await pressSection(page, address);
}

// Longer than the 3 s a page file is waited for, also on a busy machine.
export const reload = (page: Page) => page.reload({ timeout: 30_000 });

// A wait for docket that no load of a test comes near.
export const aLongWait = 60_000;

// The waits of docket's worker a step may lengthen: "patience" for docket before
// it shows the kept page, and "silence" before it gives up a download that sends
// nothing. Waits are told apart by their length, so another that is as long, as
// the limit on a write is to "silence", is lengthened with the one named.
type WorkersWait = "patience" | "silence";

// The ms of that wait in docket's running worker, as its own script has it.
export const workersOwnWait = ({ context }: Device, wait: WorkersWait = "patience") =>
  context.serviceWorkers()[0].evaluate<number>(wait);

// Has docket's running worker wait ms where it would wait its own time, in each
// wait it starts from now on: whatever else it gives as long as that is
// lengthened with it. A call replaces the one before it, so only the wait it
// names is lengthened afterwards. With aLongWait a step is not decided by how
// busy the machine is. A worker the browser starts anew waits its own times.
export async function workerWaits(device: Device, ms: number, wait: WorkersWait = "patience") {
  const [worker] = device.context.serviceWorkers();
  await worker.evaluate(
    ({ own, ms }) => {
      const scope = self as unknown as { setTimeout: Function; startedWith?: Function };
      const set = (scope.startedWith ??= scope.setTimeout.bind(self));
      scope.setTimeout = (done: () => void, after: number) => set(done, after === own ? ms : after);
    },
    { own: await workersOwnWait(device, wait), ms },
  );
}

// Waits until the download the worker left going behind a shown page has ended,
// which nothing on the page or in the cache tells of.
export async function lateDownloadEnded({ context }: Device) {
  const [worker] = context.serviceWorkers();
  await expect
    .poll(() => worker.evaluate("behind === null"), { message: "the late download should end", timeout: 20_000 })
    .toBe(true);
}

// The page was handed out without a long wait for docket, whose limit is 3 s.
export async function expectNotWaitedFor(page: Page, within = 6000) {
  await expect.poll(() => firstByteAfter(page), { message: "ms from the load's start to the page's first byte" }).toBeLessThan(within);
}

// The ms from the load's start to the page's first byte. Read from the
// navigation's timing, which leaves out the time a loaded machine takes to run
// and draw the page.
const firstByteAfter = (page: Page) =>
  page.evaluate(() => {
    const [load] = performance.getEntriesByType("navigation") as PerformanceNavigationTiming[];
    return load.responseStart - load.startTime;
  });

// The connection line once docket cannot be reached and nothing waits to send.
export const noConnection =
  "No connection: the board may be out of date. Reload (text you have typed but not sent is lost)";

// The build of the page docket now serves, and of the page the worker keeps.
export const servedBuild = async (server: Server) =>
  (await fetch(`${server.url}/`)).headers.get("docket-page-build");
export const keptBuild = (page: Page) =>
  page.evaluate(async () => {
    const kept = await (await caches.open("docket-page")).match("/");
    return kept?.headers.get("docket-page-build");
  });

// The thread and the answer of each answer in docket's log.
export const answeredInLog = (server: Server) =>
  linesInLog(server, "card.answered").map((line) => [line.data.card, line.data.answer]);

// What the page keeps of its last loads, the one written longest ago first.
export type Load = {
  page: string;
  at: number;
  how: string;
  served: string;
  answered: number | null;
  entries: { hidden?: number; shown?: number; reload?: number; failed?: { last: number; answered: number | null; tests: object } }[];
};

// The connection record, its newest load, and how that load's page was served.
export const record = (page: Page) =>
  page.evaluate(() => JSON.parse(localStorage.getItem("docket.connection") ?? "[]") as Load[]);

export const newestLoad = async (page: Page) => (await record(page)).at(-1);

export const newestServed = async (page: Page) => (await newestLoad(page))?.served;

// A worker as docket served before it kept the page.
export const earlierWorker = `
self.addEventListener("push", () => {});
self.addEventListener("notificationclick", () => {});
`;
