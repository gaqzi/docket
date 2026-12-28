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
    .poll(async () => (await activeWorker(page)).active, { message: "docket's service worker should be active" })
    .toBe("activated");
  if (address !== "/") await pressSection(page, address);
}

// Longer than the 3 s a page file is waited for.
export const reload = (page: Page) => page.reload({ timeout: 10_000 });

// The ms from the load's start to the page's first byte. Read from the
// navigation's timing, which leaves out the time a loaded machine takes to run
// and draw the page.
export const firstByteAfter = (page: Page) =>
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
