// That the page comes up from the service worker when docket cannot be reached,
// and that what you pick there, and what it records of its loads, reaches
// docket. The cases: the Elm and Go tests of connection.

import { test, expect, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import {
  addresses,
  everything,
  pageFiles,
  passAll,
  runSideBySide,
  type Device,
  type Proxy,
  type Replies,
} from "../helpers/connection";
import type { Server } from "../helpers/docket";
import {
  bar,
  currentSection,
  filedLine,
  pressSection,
  reportField,
  sectionNames,
  setHidden,
  syncLine,
} from "../helpers/screen";
import { session } from "../helpers/session";
import { entries } from "../feed/you";
import { notSentLine, pick, thread, whilePickAnswered } from "../threads/you";
import {
  answeredInLog,
  earlierWorker,
  expectNotWaitedFor,
  type Load,
  newestLoad,
  newestServed,
  noConnection,
  openDocket,
  record,
  reload,
} from "./you";

// Docket's page, with its style: only style.css fixes the bar.
async function expectDocketsPage(page: Page) {
  await expect(bar(page), "docket's page should be shown, with its style").toHaveCSS("position", "fixed");
}

async function expectNoConnection(page: Page) {
  await expect(syncLine(page)).toHaveText(noConnection, { useInnerText: true, timeout: 20_000 });
}

const expectCurrentSection = (page: Page, address: string) =>
  expect(currentSection(page)).toHaveText(new RegExp(`^${sectionNames[address]}`));

// Each load of the connection record says how its page was served.
const expectServed = (page: Page, served: string) =>
  expect.poll(() => newestServed(page), { message: "how the newest load was served" }).toBe(served);

// The tests of the newest load's last run of failed checks.
const newestTests = async (page: Page) =>
  (await newestLoad(page))?.entries.findLast((entry) => entry.failed)?.failed!.tests;

// A load of some other page, as storage holds it.
const otherLoad = (page: string): Load => ({
  page,
  at: 1,
  how: "navigate",
  served: "docket",
  answered: null,
  entries: [],
});

// The session that asks on a device and puts on its feed.
const asking = ({ server }: Device) => session(server.url, "s1", "/work/shop");

// The page's own script, where the shell starts Elm.
declare const app: { ports: Record<"screenAsked" | "connectionTested", { send: (value: unknown) => void }> };
declare function storeConnection(write: { load: Load; start: { was: string; tidied: string } }): void;

// Whether the page has just updated, and taken in the worker's sign of life for
// its load's first run of failed checks, when the event is dispatched.
type Before = "idle" | "just updated";

// Returns as one more failed check is in the record: a poll under way as the
// page hides would fail after it and begin a run of its own.
const nextFailedCheck = (page: Page) =>
  page.evaluate(async () => {
    const lastFailedAt = () => {
      const kept = JSON.parse(localStorage.getItem("docket.connection")!) as Load[];
      return kept.at(-1)!.entries.findLast((entry) => entry.failed)!.failed!.last;
    };
    const was = lastFailedAt();
    const giveUp = Date.now() + 10_000;
    while (lastFailedAt() === was) {
      if (Date.now() > giveUp) throw new Error("no further failed check came into the connection record in 10 s");
      await new Promise((done) => setTimeout(done, 10));
    }
  });

// Hides the page, with the record given put in storage first, if one is. Another
// tab's load is written as the event ends. Returns the record as the event left
// it and as it stands once the writes the page had queued by then have run, and
// this load's last entry in each of those writes.
const hide = (page: Page, before: Before, seed?: Load[]) =>
  page.evaluate(
    async ({ before, seed, theirs }) => {
      const kept = () => JSON.parse(localStorage.getItem("docket.connection")!) as Load[];
      const keep = (loads: Load[]) => localStorage.setItem("docket.connection", JSON.stringify(loads));
      if (seed) keep(seed);
      if (before === "just updated") {
        app.ports.screenAsked.send({ screen: "board", project: null, day: null });
        app.ports.connectionTested.send({ run: 1, worker: true });
      }
      Object.defineProperty(document, "hidden", { configurable: true, get: () => true });
      Object.defineProperty(document, "visibilityState", { configurable: true, get: () => "hidden" });
      document.dispatchEvent(new Event("visibilitychange"));
      const atEvent = kept();
      const own = atEvent.at(-1)!.page;
      keep([...atEvent, theirs]);
      // Each write is noted as it is made: several can run between two timers of
      // ours, so reading the record from a timer would miss all but the last.
      const written: Load["entries"][number][] = [];
      const { setItem } = Storage.prototype;
      Storage.prototype.setItem = function (key: string, value: string) {
        setItem.call(this, key, value);
        written.push((JSON.parse(value) as Load[]).find((load) => load.page === own)!.entries.at(-1)!);
      };
      // A queued write waits for a timer, which runs ahead of these.
      for (let tick = 0; tick < 10; tick++) await new Promise((done) => setTimeout(done));
      Storage.prototype.setItem = setItem;
      const later = kept();
      return { atEvent, written, later, ownLater: later.find((load) => load.page === own)! };
    },
    { before, seed, theirs: otherLoad("theirs") },
  );

// Presses Reload, and returns the newest load's entries as the click left them,
// before the page can load anew. "hidden and overwritten": the page is hidden
// first, and another tab then puts back the record as it was before that.
const pressReload = (page: Page, before: Before | "hidden and overwritten") =>
  syncLine(page)
    .getByRole("button", { name: "Reload" })
    .evaluate((button: HTMLElement, before) => {
      if (before === "just updated") {
        app.ports.screenAsked.send({ screen: "board", project: null, day: null });
        app.ports.connectionTested.send({ run: 1, worker: true });
      }
      if (before === "hidden and overwritten") {
        const older = localStorage.getItem("docket.connection")!;
        // Keeps Elm's port busy, so that it cannot write the hide's entry, and
        // so end the guard on it, before Reload is pressed.
        app.ports.screenAsked.send({ screen: "board", project: null, day: null });
        document.dispatchEvent(new Event("visibilitychange"));
        localStorage.setItem("docket.connection", older);
      }
      button.click();
      return (JSON.parse(localStorage.getItem("docket.connection")!) as Load[]).at(-1)!.entries;
    }, before);

// Files the docket's first report, and returns the record it took along: the
// connection in the report's page.json.
async function fileReport(page: Page, server: Server, text: string): Promise<Load[]> {
  await expectDocketsPage(page);
  await page.keyboard.press("~");
  await reportField(page).fill(text);
  await reportField(page).press("Enter");
  await expect(filedLine(page)).toHaveText("Filed r1");
  return JSON.parse(readFileSync(join(server.dir, "reports", "r1", "page.json"), "utf8")).connection;
}

test("the page comes up though docket cannot be reached", { tag: "@long" }, async ({ browser }) => {
  const comesUp = (
    address: string,
    unreachable: (proxy: Proxy) => Promise<void> | void,
    served: string,
    // The default is for loads that docket fails at once. It does not show that
    // they skipped the 3 s.
    within = 4000,
  ) => async (device: Device) => {
      const { page, proxy } = device;
      // A section is pressed; what an address has beyond it is loaded.
      const section = address.split("?")[0];
      await openDocket(device, section);
      if (section !== address) await page.goto(`${proxy.url}${address}`);
      await unreachable(proxy);

      await reload(page);

      await expectNotWaitedFor(page, within);
      await expectDocketsPage(page);
      await expectCurrentSection(page, section);
      await expect(page).toHaveURL(`${proxy.url}${address}`);
      await expectNoConnection(page);
      await expectServed(page, served);
    };
  const refused = (proxy: Proxy) => proxy.refuse();
  const replying = (replies: Replies) => (proxy: Proxy) => {
    proxy.replies = replies;
  };

  await runSideBySide(browser, {
    "connections refused, on /: the page comes up on Threads and says No connection": comesUp("/", refused, "kept-network-error"),

    "docket's address answers 502, on /work: the page comes up and says No connection": comesUp(
      "/work",
      replying(everything("bad gateway")),
      "kept-5xx",
    ),

    "docket takes requests and never replies, on /backlog: the page comes up and says No connection": comesUp(
      "/backlog",
      replying(everything("silence")),
      "kept-late",
      6000,
    ),

    "docket sends the page but refuses every other request, on /: the page comes up and says No connection": comesUp(
      "/",
      replying((path) => (addresses.includes(path) ? "pass" : "drop")),
      "kept-network-error",
    ),

    "connections refused, on /work: the page comes up on Work": comesUp("/work", refused, "kept-network-error"),

    "connections refused, on /backlog: the page comes up on Backlog": comesUp("/backlog", refused, "kept-network-error"),

    "connections refused, on /trends?project=alpha: the page comes up on Trends": comesUp(
      "/trends?project=alpha",
      refused,
      "kept-network-error",
    ),

    "connections refused, on /feed: the open page keeps the last feed, and comes up on Feed": async (device) => {
      await asking(device).putsOnFeed("Landed shop-12 on main", "It is on main.");
      const shownEntries = entries(device.page);
      const refusedWithTheFeedKept = async (proxy: Proxy) => {
        await expect(shownEntries).toContainText(["Landed shop-12 on main"]);
        await proxy.refuse();
        await expect(syncLine(device.page)).toContainText("No connection", { timeout: 20_000 });
        await expect(shownEntries, "the last feed the page got").toContainText(["Landed shop-12 on main"]);
      };
      await comesUp("/feed", refusedWithTheFeedKept, "kept-network-error")(device);
    },

    "you reload without docket, and it comes back: you see the threads with no further reload": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/backlog");
      await proxy.refuse();
      await reload(page);
      await expectDocketsPage(page);
      await expectNoConnection(page);
      await asking(device).asks([{ question: "Which port?", options: ["8080", "9090"] }]);
      // Gone after any load of the page.
      await page.evaluate(() => Object.assign(window, { sameLoad: true }));

      await proxy.accept();

      await pressSection(page, "/");
      await expect(thread(page, "Which port?")).toContainText("Which port?");
      await expect(syncLine(page)).toHaveCount(0);
      expect(await page.evaluate(() => "sameLoad" in window), "with no further reload").toBe(true);
    },

    "a browser that refuses the page's own requests: you still get new threads, and your pick is sent": async (device) => {
      const { page } = device;
      await openDocket(device);
      // Loaded with the worker there, as the loads after the first are.
      await reload(page);
      await expectDocketsPage(page);
      // Reaches only what the page sends itself, as an iPhone refuses only that.
      await page.route("**/api/**", (route) => route.abort());
      await asking(device).asks([{ question: "Which port?", options: ["8080", "9090"] }]);

      const port = thread(page, "Which port?");
      await expect(port).toContainText("Which port?");
      await pick(port, "8080 (suggested)");

      await expect
        .poll(() => answeredInLog(device.server), { message: "the pick, once" })
        .toEqual([["c1", "8080"]]);
      await expect(syncLine(page)).toHaveCount(0);
    },

    "the reply to your pick is lost on its way through the worker: the pick counts once": async (device) => {
      const { page, proxy } = device;
      await openDocket(device);
      await reload(page);
      await asking(device).asks([{ question: "Which port?", options: ["8080", "9090"] }]);
      const port = thread(page, "Which port?");
      await expect(port).toContainText("Which port?");
      let sent = 0;
      proxy.replies = (path) => (path === "/api/threads/c1/answer" && ++sent === 1 ? "lost" : "pass");

      await pick(port, "8080 (suggested)");

      await expect.poll(() => sent, { message: "times the pick was sent", timeout: 20_000 }).toBe(2);
      await expect(syncLine(page)).toHaveCount(0);
      expect(answeredInLog(device.server), "the pick once").toEqual([["c1", "8080"]]);
    },

    "you force-close the page: your first report after it tells what happened before": async (device) => {
      const { context, page, proxy, server } = device;
      await openDocket(device);
      await proxy.refuse();
      // Its threads were shown, so the line says since when.
      await expect(syncLine(page)).toContainText("No connection since", { timeout: 20_000 });
      const p1 = (await newestLoad(page))!.page;
      proxy.replies = everything("silence");
      await proxy.accept();
      const reloaded = page.waitForEvent("load");

      const atClick = await pressReload(page, "just updated");

      await reloaded;
      expect(atClick.at(-1), "kept by the time the page is asked to reload").toEqual({ reload: expect.any(Number) });
      // Ends the checks under way, rather than waiting 10 s for each.
      await proxy.refuse();
      await expectNoConnection(page);
      await expect
        .poll(() => newestTests(page), { message: "the test of the run, with docket's worker asked" })
        .toMatchObject({ made: 1, offline: 0, worker: 1 });
      const p2 = (await newestLoad(page))!.page;
      await page.close();
      proxy.replies = passAll;
      await proxy.accept();
      const reopened = await context.newPage();
      await reopened.goto(`${proxy.url}/`);
      await expect
        .poll(async () => (await newestLoad(reopened))?.answered, { message: "the reopened page's first answer" })
        .toEqual(expect.any(Number));

      const p3 = (await newestLoad(reopened))!.page;

      const connection = await fileReport(reopened, server, "stuck again");

      expect(connection).toMatchObject([
        { page: p1, how: "navigate", served: "docket" },
        { page: p2, how: "reload", served: "kept-late" },
        { page: p3, how: "navigate", answered: expect.any(Number) },
      ]);
      const [first, second] = connection;
      expect(first.entries.map((entry) => Object.keys(entry)[0]).join(" ")).toContain("failed reload");
      expect(second.entries).toContainEqual({ failed: expect.objectContaining({ answered: null }) });
    },

    "no network and a silent worker: the record says so, and your leaving and your Reload are kept at once": async (device) => {
      const { page, proxy } = device;
      const withSilentWorker = (replies: Replies): Replies => (path) =>
        path === "/sw.js" ? { script: earlierWorker } : replies(path);
      proxy.replies = withSilentWorker(passAll);
      await openDocket(device);
      // Loaded with the worker there, as the loads after the first are.
      await reload(page);
      await page.evaluate(() => Object.defineProperty(navigator, "onLine", { get: () => false }));

      proxy.replies = withSilentWorker((path) => (path === "/api/snapshot" ? "drop" : "pass"));

      await expect
        .poll(() => newestTests(page), { message: "the test of the run", timeout: 20_000 })
        .toEqual({ made: 1, offline: 1, worker: 0, other: 1, otherFirst: expect.any(Number) });

      await nextFailedCheck(page);
      const hidden = await hide(page, "just updated");

      const failed = { failed: expect.anything() };
      expect(hidden.atEvent.at(-1)!.entries, "kept by the time the event ends").toEqual([
        failed,
        { hidden: expect.any(Number) },
      ]);
      expect(hidden.written, "kept by each write after it").toEqual([{ hidden: expect.any(Number) }]);
      expect(hidden.ownLater.entries, "still kept, with what the page took in before it").toEqual([
        { failed: expect.objectContaining({ tests: expect.objectContaining({ worker: 1 }) }) },
        { hidden: expect.any(Number) },
      ]);

      // The page is still hidden, as the step's hide left it.
      const atClick = await pressReload(page, "hidden and overwritten");

      expect(atClick.at(-1), "kept by the time the page is asked to reload").toEqual({ reload: expect.any(Number) });
    },

    "you have docket open in two tabs: each keeps the other's loads": async (device) => {
      const { context, page, proxy } = device;
      await openDocket(device);
      // The first tab's own writes are done once it has been answered.
      await expect
        .poll(async () => (await newestLoad(page))?.answered, { message: "the first tab's first answer" })
        .toEqual(expect.any(Number));
      // A load that starts leaves out a kept one it cannot use.
      await page.evaluate(
        (unusable) => {
          const kept = JSON.parse(localStorage.getItem("docket.connection")!);
          localStorage.setItem("docket.connection", JSON.stringify([...kept, unusable]));
        },
        { ...otherLoad("unusable"), served: "x" },
      );
      const second = await context.newPage();
      await second.goto(`${proxy.url}/`);
      await expect
        .poll(async () => (await record(second)).map((load) => typeof load.answered), { message: "both loads kept" })
        .toEqual(["number", "number"]);
      const [one, two] = await record(second);

      const first = await hide(page, "idle");

      expect(first.atEvent, "the hidden tab's load, put last by the time the event ends").toEqual([
        two,
        { ...one, entries: [{ hidden: expect.any(Number) }] },
      ]);
      expect(first.later, "another tab's load, written as the event ended").toContainEqual(otherLoad("theirs"));
      await setHidden(page, false);
      await expect
        .poll(async () => (await newestLoad(second))?.entries, { message: "the tab shown again" })
        .toEqual([{ hidden: expect.any(Number) }, { shown: expect.any(Number) }]);

      // The hidden tab's load with 20 entries, among 8 others: one over each limit.
      const entries = Array.from({ length: 20 }, (_, i) => ({ shown: i + 1 }));
      const [, ...newerEntries] = entries;
      const [oldest, ...others] = ["o1", "o2", "o3", "o4", "o5", "o6", "o7"].map(otherLoad);

      // "just updated" keeps Elm's port busy, so only the shell's put is in storage
      // as the event ends. Idle, Elm writes its own load over the seeded entries.
      const { atEvent } = await hide(page, "just updated", [oldest, { ...one, entries }, ...others, two]);

      expect(atEvent, "the seeded load, put last by the time the event ends, within both limits").toEqual([
        ...others,
        two,
        { ...one, entries: [...newerEntries, { hidden: expect.any(Number) }] },
      ]);

      // A load's start, with another tab's load kept since Elm read the text. The
      // load lacks the hidden entry, which Elm has sent since the shell put it.
      const hidden = atEvent.at(-1)!;
      const own = { ...hidden, entries: hidden.entries.slice(0, -1) };
      const started = await page.evaluate(
        ({ own, since }) => {
          localStorage.setItem("docket.connection", JSON.stringify([since]));
          storeConnection({ load: own, start: { was: "[]", tidied: "[]" } });
          return JSON.parse(localStorage.getItem("docket.connection")!) as Load[];
        },
        { own, since: otherLoad("since") },
      );

      expect(started, "both loads, the starting one put last").toEqual([otherLoad("since"), own]);
    },

    "storage takes nothing: your report lacks only the earlier loads": async (device) => {
      const { context, page, server } = device;
      await context.addInitScript(() => {
        const refuse = () => {
          throw new DOMException("storage takes nothing", "SecurityError");
        };
        Object.assign(Storage.prototype, { getItem: refuse, setItem: refuse });
      });
      await openDocket(device);

      const connection = await fileReport(page, server, "no storage");

      expect(connection).toMatchObject([{ how: "navigate", served: "docket" }]);
    },

    "you pick on two kept pages: each pick counts once": async (device) => {
      const { page, proxy } = device;
      await asking(device).asks([
        { question: "Which port?", options: ["8080", "9090"] },
        { question: "Which title?", options: ["yes", "no"] },
      ]);
      await openDocket(device);
      await expect(thread(page, "Which title?")).toContainText("Which title?");
      await pressSection(page, "/work");
      proxy.replies = pageFiles("unfinished");
      const pickOnThreads = async (question: string, option: string) => {
        await pressSection(page, "/");
        const picked = thread(page, question);
        await pick(picked, `${option} (suggested)`);
        await expect(whilePickAnswered(picked)).toHaveCount(1);
        await pressSection(page, "/work");
      };

      await reload(page);
      await expectNotWaitedFor(page);
      await pickOnThreads("Which port?", "8080");
      await reload(page);
      await expectNotWaitedFor(page);
      await pickOnThreads("Which title?", "yes");

      await pressSection(page, "/");
      await expect.poll(() => answeredInLog(device.server).length, { message: "both picks in docket's log" }).toBe(2);
      await expect(notSentLine(page.locator("body")), "nothing left to send").toHaveCount(0);
      expect(answeredInLog(device.server).sort(), "each pick once").toEqual([
        ["c1", "8080"],
        ["c2", "yes"],
      ]);
    },
  });
});
