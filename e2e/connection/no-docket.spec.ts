// Browser test of reloading while docket cannot be reached. It alone proves
// that the service worker docket serves brings the page up, with its style and
// on the tab the owner was on, with the last feed staying on the open one, when
// the real server's replies are refused, 502, missing or late, and waits under
// 4 s for those missing or late; that docket's
// 4xx reply for the page is shown as it is, and one for another page file alone
// brings up the kept page, neither replacing it; that the board then comes back
// by itself; that picks made on such pages reach docket once,
// also while a new worker's downloads hang; that the worker sends the page's
// requests to docket, so that a browser refusing the page's own does no harm,
// and a pick whose reply is lost on that way lands once; that a reload which reaches docket
// brings the newer build and keeps it for later, also when the next reload comes
// before the late one has arrived, and when an earlier download hangs, while one
// that is still arriving is let finish however long it takes; that a reload
// turned away for an earlier download still gets the newer build, and a late
// older one never replaces it; that such a reload costs one more download, not a
// chain of them, and a finished one leaves room for the next; that a build which
// arrives while another is being kept leaves a whole set, and that neither a
// write which never ends nor one which fails stops later builds being kept; that
// a reply naming no build is neither shown nor kept, and a page the worker cannot
// rewrite is shown as served and not kept, while one that cannot say how it was
// served is shown and kept;
// that one load never mixes two builds; that docket started from the home screen
// comes up the same way; that a report and the style guide do not; and that a
// worker installed earlier takes up this one with nothing for the owner to do.
// Of the connection record (localStorage docket.connection, and connection in a
// report's page.json) it alone proves that the first report after a force-close
// holds the loads before it, that each load says how its page was served, that
// hiding and Reload are kept by the time their event ends, also just after the
// page took something in, and a Reload also after another tab wrote an older
// record; that a hidden load's entry stays kept while the page's own writes run,
// which leave another tab's later load alone, and that once one of them holds
// it, a load without it is written again; that a hide keeps only the newest
// 20 entries and 8 loads; that a load which starts leaves out a kept one it
// cannot use; that showing is kept, that a test notes a browser with no network,
// that the worker docket serves gives a sign of life and one that gives none is
// counted so, that two tabs keep each other's loads, also one written after the
// text a starting load was tidied from, and that a report is filed with its own
// load when storage takes nothing. The record's rules are elm-test (web/tests).
// Each step is a scenario of its own, run side by side with its own browser
// context, docket and proxy in front of docket.
//
// That a pushed notification is still shown, and that pressing it opens docket,
// is e2e/page/notifications.spec.ts, against the same worker. No lower layer runs a
// service worker; what the page shows on its connection line is elm-test
// (web/tests).

import { test, expect, type Browser, type BrowserContext, type Page } from "@playwright/test";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { createServer, request as send, type IncomingMessage, type ServerResponse } from "node:http";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { listenRetried, Server, startServer } from "../helpers/docket";
import { buildRestyled } from "../helpers/restyled";
import { setHidden } from "../helpers/visibility";

// What the proxy does with a request: passes it on, at once or after a wait;
// drops its connection, before docket has the request or, "lost", once docket
// has answered it; answers 502; never says anything; sends the start of a
// reply and never ends it; passes the reply on in pieces over 13 s, the longest
// gap 8 s; passes a page on with its flags respelled, or without the text saying
// how it was served; answers
// as a network's sign-in page does, naming no build; answers 404; answers with a script of its
// own, or with a reply taken earlier; passes the reply on naming another build;
// or passes it on still naming the proxy, which docket refuses.
type Held = { headers: Record<string, string>; body: Buffer };
type Reply =
  | "pass"
  | { after: number }
  | "drop"
  | "bad gateway"
  | "silence"
  | "unfinished"
  | "unrewritten"
  | "in pieces"
  | "respelled"
  | "unserved"
  | "sign in"
  | "not found"
  | "lost"
  | { script: string }
  | { held: Held }
  | { build: string };
type Replies = (path: string) => Reply;

const addresses = ["/", "/work", "/backlog", "/feed"];
const isPageFile = (path: string) => [...addresses, "/app.js", "/style.css"].includes(path);

const passAll: Replies = () => "pass";
const all = (reply: Reply): Replies => () => reply;
const pageFiles = (reply: Reply): Replies => (path) => (isPageFile(path) ? reply : "pass");

const contentType = (path: string) =>
  path === "/app.js" ? "text/javascript" : path === "/style.css" ? "text/css" : "text/html; charset=utf-8";

// Stands in front of docket, as the HTTPS address does.
async function startProxy(target: string) {
  const proxy = {
    url: "",
    target,
    replies: passAll,
    // Closes the listener and every connection, so that new ones are refused.
    refuse: () =>
      new Promise<void>((done) => {
        if (!listener.listening) return done();
        listener.close(() => done());
        listener.closeAllConnections();
      }),
    accept: () => listenRetried(listener, port),
    close: async () => {
      timers.forEach(clearTimeout);
      await proxy.refuse();
    },
  };
  const timers = new Set<NodeJS.Timeout>();

  // Sends the reply's headers at once and its body in 4 pieces. The 8 s between
  // the first two is under the worker's 10 s limit on silence.
  const sendInPieces = async (reply: IncomingMessage, res: ServerResponse) => {
    res.flushHeaders();
    const body = Buffer.concat(await reply.toArray());
    const times = [1000, 9000, 11_000, 13_000];
    const size = Math.ceil(body.length / times.length);
    times.forEach((after, i) => {
      const timer = setTimeout(() => {
        timers.delete(timer);
        res.write(body.subarray(i * size, (i + 1) * size));
        if (i === times.length - 1) res.end();
      }, after);
      timers.add(timer);
    });
  };

  // Sends a page with a text spelled another way, so that the worker's rewrite
  // does not find it.
  const sendRespelled = async (reply: IncomingMessage, res: ServerResponse, [from, to]: [string, string]) => {
    const body = Buffer.concat(await reply.toArray())
      .toString()
      .replace(from, to);
    const { "content-length": _, "transfer-encoding": __, ...headers } = reply.headers;
    res.writeHead(reply.statusCode!, { ...headers, "content-length": Buffer.byteLength(body) }).end(body);
  };

  const passOn = (
    req: IncomingMessage,
    res: ServerResponse,
    {
      rewrite = true,
      inPieces = false,
      lost = false,
      respelled = undefined as [string, string] | undefined,
      build = "",
    } = {},
  ) => {
    const headers = { ...req.headers };
    // Docket serves only requests that name its own address.
    if (rewrite) {
      headers.host = new URL(proxy.target).host;
      if (headers.origin) headers.origin = proxy.target;
    }
    const upstream = send(`${proxy.target}${req.url}`, { method: req.method, headers, agent: false }, (reply) => {
      if (lost) return void reply.resume().on("end", () => res.destroy());
      if (respelled) return void sendRespelled(reply, res, respelled);
      res.writeHead(reply.statusCode!, build ? { ...reply.headers, "docket-page-build": build } : reply.headers);
      if (inPieces) void sendInPieces(reply, res);
      else reply.pipe(res);
    });
    upstream.on("error", () => (res.headersSent ? res.destroy() : res.writeHead(502).end()));
    res.on("close", () => upstream.destroy());
    req.pipe(upstream);
  };

  const listener = createServer((req, res) => {
    const path = new URL(req.url!, "http://proxy").pathname;
    const reply = proxy.replies(path);
    if (reply === "pass") return passOn(req, res);
    if (reply === "unrewritten") return passOn(req, res, { rewrite: false });
    if (reply === "in pieces") return passOn(req, res, { inPieces: true });
    if (reply === "lost") return passOn(req, res, { lost: true });
    if (reply === "respelled") return passOn(req, res, { respelled: ["flags: {page:", "flags: { page:"] });
    if (reply === "unserved") return passOn(req, res, { respelled: ['served: "docket"', 'served:"docket"'] });
    if (reply === "sign in") return void res.writeHead(200, { "content-type": contentType("/") }).end("<p>sign in</p>");
    if (reply === "drop") return void req.socket.destroy();
    if (reply === "bad gateway") return void res.writeHead(502).end("Bad Gateway");
    if (reply === "silence") return;
    if (reply === "not found") return void res.writeHead(404).end("404 page not found");
    if (reply === "unfinished") {
      res.writeHead(200, { "content-type": contentType(path), "content-length": "1000000" });
      return void res.write(" ");
    }
    if ("held" in reply) return void res.writeHead(200, reply.held.headers).end(reply.held.body);
    if ("script" in reply) return void res.writeHead(200, { "content-type": "text/javascript" }).end(reply.script);
    if ("build" in reply) return passOn(req, res, { build: reply.build });
    const timer = setTimeout(() => {
      timers.delete(timer);
      if (!req.socket.destroyed) passOn(req, res);
    }, reply.after);
    timers.add(timer);
  });

  let port = 0;
  await proxy.accept();
  port = (listener.address() as AddressInfo).port;
  proxy.url = `http://127.0.0.1:${port}`;
  return proxy;
}

type Proxy = Awaited<ReturnType<typeof startProxy>>;

// One owner's device and the docket it reaches through the proxy.
type Device = {
  context: BrowserContext;
  page: Page;
  proxy: Proxy;
  server: Server;
  // Restarts docket from another binary, behind the same address.
  restart: (binary: string) => Promise<void>;
};

async function onDevice(browser: Browser, run: (device: Device) => Promise<void>) {
  let server: Server | undefined;
  let proxy: Proxy | undefined;
  let context: BrowserContext | undefined;
  try {
    server = await startServer();
    proxy = await startProxy(server.url);
    context = await browser.newContext();
    // So that a step fails by itself, well before the test's time is up.
    context.setDefaultTimeout(10_000);
    const device: Device = {
      context,
      page: await context.newPage(),
      proxy,
      server,
      restart: async (binary) => {
        server!.stop();
        server = await startServer([], undefined, {}, undefined, binary);
        device.server = server;
        device.proxy.target = server.url;
      },
    };
    await run(device);
  } finally {
    await context?.close();
    await proxy?.close();
    server?.stop();
  }
}

const bar = (page: Page) => page.locator('[data-piece="bar"]');
const heading = (page: Page) => bar(page).locator("h1");
const tabs = (page: Page) => page.locator('[data-piece="tabs"]');
const sync = (page: Page) => page.locator('[data-piece="sync"]');
const newer = (page: Page) => page.locator('[data-piece="reload"]');

const tabNames: Record<string, RegExp> = { "/": /^Threads/, "/work": /^Work/, "/backlog": /^Backlog/, "/feed": /^Feed/ };
const pressTab = async (page: Page, address: string) => {
  await tabs(page).getByRole("link", { name: tabNames[address] }).click();
  await expect(page).toHaveURL(new RegExp(`:\\d+${address}$`));
};

const activeWorker = (page: Page) =>
  page.evaluate(async () => {
    const { installing, waiting, active } = await navigator.serviceWorker.ready;
    return { installing: !!installing, waiting: !!waiting, active: active?.state };
  });

// "Docket has been opened": loaded from docket, its service worker active. The
// owner is then left on the address given.
async function openDocket({ page, proxy }: Device, address = "/") {
  await page.goto(`${proxy.url}/`);
  await expect
    .poll(async () => (await activeWorker(page)).active, { message: "docket's service worker should be active" })
    .toBe("activated");
  if (address !== "/") await pressTab(page, address);
}

// Waits until the kept page is of the build docket now serves.
const expectKept = async ({ page, server }: Device) => {
  const build = (await fetch(`${server.url}/`)).headers.get("docket-page-build");
  expect(build, "docket names its build").toBeTruthy();
  await expect
    .poll(
      () =>
        page.evaluate(async () => {
          const kept = await (await caches.open("docket-page")).match("/");
          return kept?.headers.get("docket-page-build");
        }),
      { message: "the newer build should be kept", timeout: 20_000, intervals: [100] },
    )
    .toBe(build);
};

// Longer than the 3 s a page file is waited for.
const reload = (page: Page) => page.reload({ timeout: 10_000 });

// The page was handed out without a long wait for docket: docket's limit is 3 s.
// Read from the navigation's timing, which leaves out the time a loaded machine
// takes to run and draw the page.
async function expectNotWaitedFor(page: Page) {
  const waited = await page.evaluate(() => {
    const [load] = performance.getEntriesByType("navigation") as PerformanceNavigationTiming[];
    return load.responseStart - load.startTime;
  });
  expect(waited, "ms from the load's start to the page's first byte").toBeLessThan(4000);
}

// Docket's page, with its style: only style.css fixes the bar.
async function expectDocketsPage(page: Page) {
  await expect(bar(page), "docket's page should be shown, with its style").toHaveCSS("position", "fixed");
}

const noConnection =
  "No connection: the board may be out of date. Reload (text you have typed but not sent is lost)";

async function expectNoConnection(page: Page) {
  await expect(sync(page)).toHaveText(noConnection, { useInnerText: true, timeout: 20_000 });
}

const expectCurrentTab = (page: Page, address: string) =>
  expect(tabs(page).locator('a[aria-current="page"]')).toHaveText(tabNames[address]);

const expectEarlierStyle = async (page: Page) => {
  await expectDocketsPage(page);
  await expect(heading(page), "the earlier style").toHaveCSS("letter-spacing", "normal");
};

const expectChangedStyle = async (page: Page) => {
  await expectDocketsPage(page);
  await expect(heading(page), "the changed style").toHaveCSS("letter-spacing", "7px");
};

const ask = async ({ page, server }: Device, questions: [string, string[]][]) => {
  const posted = await page.request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      kind: "story",
      briefing: "the next step",
      asks: questions.map(([question, options]) => ({
        question,
        options,
        recommendation: options[0],
        why: "It is the simplest.",
      })),
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
};

const putOnFeed = async ({ page, server }: Device, title: string) => {
  const posted = await page.request.post(`${server.url}/api/feed`, {
    headers: { "Docket-Change": "setup:f1" },
    data: { session: "s1", project: "/work/shop", title, text: "It is on main." },
  });
  expect(posted.status(), "POST /api/feed should succeed").toBe(200);
};

const answeredInLog = (server: Server) =>
  readFileSync(server.log, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line))
    .filter((line) => line.action === "card.answered")
    .map((line) => [line.data.card, line.data.answer]);

// What the page keeps of its last loads, the one written longest ago first.
type Load = {
  page: string;
  at: number;
  how: string;
  served: string;
  answered: number | null;
  entries: { hidden?: number; shown?: number; reload?: number; failed?: { answered: number | null; tests: object } }[];
};

// A load of some other page, as storage holds it.
const otherLoad = (page: string): Load => ({
  page,
  at: 1,
  how: "navigate",
  served: "docket",
  answered: null,
  entries: [],
});

const record = (page: Page) =>
  page.evaluate(() => JSON.parse(localStorage.getItem("docket.connection") ?? "[]") as Load[]);

const newestLoad = async (page: Page) => (await record(page)).at(-1);

const expectServed = (page: Page, served: string) =>
  expect.poll(async () => (await newestLoad(page))?.served, { message: "how the newest load was served" }).toBe(served);

// The tests of the newest load's last run of failed checks.
const newestTests = async (page: Page) =>
  (await newestLoad(page))?.entries.findLast((entry) => entry.failed)?.failed!.tests;

// The page's own script, where the shell starts Elm.
declare const app: { ports: Record<"screenAsked" | "connectionTested", { send: (value: unknown) => void }> };
declare function storeConnection(write: { load: Load; start: { was: string; tidied: string } }): void;

// Whether the page has just updated, and taken in the worker's sign of life for
// its load's first run of failed checks, when the event is dispatched.
type Before = "idle" | "just updated";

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
        app.ports.screenAsked.send("board");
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
  sync(page)
    .getByRole("button", { name: "Reload" })
    .evaluate((button: HTMLElement, before) => {
      if (before === "just updated") {
        app.ports.screenAsked.send("board");
        app.ports.connectionTested.send({ run: 1, worker: true });
      }
      if (before === "hidden and overwritten") {
        const older = localStorage.getItem("docket.connection")!;
        // Keeps Elm's port busy, so that it cannot write the hide's entry, and
        // so end the guard on it, before Reload is pressed.
        app.ports.screenAsked.send("board");
        document.dispatchEvent(new Event("visibilitychange"));
        localStorage.setItem("docket.connection", older);
      }
      button.click();
      return (JSON.parse(localStorage.getItem("docket.connection")!) as Load[]).at(-1)!.entries;
    }, before);

// Files the docket's first report, and returns the record it took along.
async function fileReport(page: Page, server: Server, text: string): Promise<Load[]> {
  await expectDocketsPage(page);
  await page.keyboard.press("~");
  await page.locator("#report-text").fill(text);
  await page.locator("#report-text").press("Enter");
  await expect(page.locator("#report-notice")).toHaveText("Filed r1");
  return JSON.parse(readFileSync(join(server.dir, "reports", "r1", "page.json"), "utf8")).connection;
}

// Put before docket's own worker: the write that makes build "a" the kept page
// first waits for the promise given, after the writes of its other files.
const holdingA = (until: string) => `
const put = Cache.prototype.put;
Cache.prototype.put = async function (key, reply) {
  const isPage = new Request(key).url === new URL("/", location.href).href;
  if (isPage && reply.headers.get("Docket-Page-Build") === "a") await ${until};
  return put.call(this, key, reply);
};
`;

// A worker as docket served before it kept the page.
const earlierWorker = `
self.addEventListener("push", () => {});
self.addEventListener("notificationclick", () => {});
`;

test("a reload while docket cannot be reached", { tag: "@long" }, async ({
  browser,
}) => {
  const buildDir = mkdtempSync(join(tmpdir(), "docket-offline-"));
  const restyled = buildRestyled(buildDir);
  // The steps that need it report a failed build.
  restyled.catch(() => {});

  const comesUp = (
    address: string,
    unreachable: (proxy: Proxy) => Promise<void> | void,
    served: string,
  ) => async (device: Device) => {
      const { page, proxy } = device;
      await openDocket(device, address);
      await unreachable(proxy);

      await reload(page);

      await expectNotWaitedFor(page);
      await expectDocketsPage(page);
      await expectCurrentTab(page, address);
      await expectNoConnection(page);
      await expectServed(page, served);
    };
  const refused = (proxy: Proxy) => proxy.refuse();
  const replying = (replies: Replies) => (proxy: Proxy) => {
    proxy.replies = replies;
  };

  // The newer page is there, one of its files is not: all three have not arrived.
  const fileRefused = (file: string, address: string) => async (device: Device) => {
    const { page, proxy } = device;
    await openDocket(device, address);
    await device.restart(await restyled);
    proxy.replies = (path) => (path === file ? "not found" : "pass");

    await reload(page);

    await expectEarlierStyle(page);
    await expectServed(page, "kept-other");
    // The kept set was not replaced.
    await proxy.refuse();
    await reload(page);
    await expectEarlierStyle(page);
  };

  // Docket is opened with such a worker, then reloaded with its files named as
  // build "a". Returns what sets the proxy's replies and keeps serving that
  // worker.
  const reloadHoldingA = async (device: Device, until: string) => {
    const { page, proxy, server } = device;
    const script = `${holdingA(until)}${await (await page.request.get(`${server.url}/sw.js`)).text()}`;
    const reply = (replies: Replies) => {
      proxy.replies = (path) => (path === "/sw.js" ? { script } : replies(path));
    };
    reply(passAll);
    await openDocket(device);
    reply(pageFiles({ build: "a" }));
    await reload(page);
    // a's files are written, and its page is not yet.
    expect(
      await page.evaluate(async () => {
        const cache = await caches.open("docket-page");
        const files = (await cache.keys()).filter((request) => request.url.endsWith("?build=a"));
        return { files: files.length, page: (await cache.match("/"))!.headers.get("Docket-Page-Build") === "a" };
      }),
      "what is kept of build a",
    ).toEqual({ files: 2, page: false });
    return reply;
  };

  const steps: Record<string, (device: Device) => Promise<void>> = {
    "connections refused, on /: the page comes up on Threads and says No connection": comesUp("/", refused, "kept-network-error"),

    "docket's address answers 502, on /work: the page comes up and says No connection": comesUp(
      "/work",
      replying(all("bad gateway")),
      "kept-5xx",
    ),

    "docket takes requests and never replies, on /backlog: the page comes up and says No connection": comesUp(
      "/backlog",
      replying(all("silence")),
      "kept-late",
    ),

    "docket sends the page but refuses every other request, on /: the page comes up and says No connection": comesUp(
      "/",
      replying((path) => (addresses.includes(path) ? "pass" : "drop")),
      "kept-network-error",
    ),

    "connections refused, on /work: the page comes up with the Work tab current": comesUp("/work", refused, "kept-network-error"),

    "connections refused, on /backlog: the page comes up with the Backlog tab current": comesUp("/backlog", refused, "kept-network-error"),

    "connections refused, on /feed: the open page keeps the last feed, and comes up with the Feed tab current": async (device) => {
      await putOnFeed(device, "Landed shop-12 on main");
      const entries = device.page.locator('[data-piece="feed-entry"]');
      const refusedWithTheFeedKept = async (proxy: Proxy) => {
        await expect(entries).toContainText(["Landed shop-12 on main"]);
        await proxy.refuse();
        await expect(sync(device.page)).toContainText("No connection", { timeout: 20_000 });
        await expect(entries, "the last feed the page got").toContainText(["Landed shop-12 on main"]);
      };

      await comesUp("/feed", refusedWithTheFeedKept, "kept-network-error")(device);
    },

    "the board comes back by itself after such a reload": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/backlog");
      await proxy.refuse();
      await reload(page);
      await expectDocketsPage(page);
      await expectNoConnection(page);
      await ask(device, [["Which port?", ["8080", "9090"]]]);
      // Gone after any load of the page.
      await page.evaluate(() => Object.assign(window, { sameLoad: true }));

      await proxy.accept();

      await pressTab(page, "/");
      await expect(page.locator("#card-c1")).toContainText("Which port?");
      await expect(sync(page)).toHaveCount(0);
      expect(await page.evaluate(() => "sameLoad" in window), "with no further reload").toBe(true);
    },

    "a page whose own requests the browser refuses gets the board and sends picks through the worker": async (device) => {
      const { page } = device;
      await openDocket(device);
      // Loaded with the worker there, as the loads after the first are.
      await reload(page);
      await expectDocketsPage(page);
      // Reaches only what the page sends itself, as an iPhone refuses only that.
      await page.route("**/api/**", (route) => route.abort());
      await ask(device, [["Which port?", ["8080", "9090"]]]);

      const card = page.locator("#card-c1");
      await expect(card).toContainText("Which port?");
      await card.getByRole("button", { name: "8080 (suggested)" }).click();

      await expect
        .poll(() => answeredInLog(device.server), { message: "the pick, once" })
        .toEqual([["c1", "8080"]]);
      await expect(sync(page)).toHaveCount(0);
    },

    "a pick sent through the worker whose reply is lost lands once": async (device) => {
      const { page, proxy } = device;
      await openDocket(device);
      await reload(page);
      await ask(device, [["Which port?", ["8080", "9090"]]]);
      const card = page.locator("#card-c1");
      await expect(card).toContainText("Which port?");
      let sent = 0;
      proxy.replies = (path) => (path === "/api/cards/c1/answer" && ++sent === 1 ? "lost" : "pass");

      await card.getByRole("button", { name: "8080 (suggested)" }).click();

      await expect.poll(() => sent, { message: "times the pick was sent", timeout: 20_000 }).toBe(2);
      await expect(sync(page)).toHaveCount(0);
      expect(answeredInLog(device.server), "the pick once").toEqual([["c1", "8080"]]);
    },

    "the first report after a force-close tells what happened before it": async (device) => {
      const { context, page, proxy, server } = device;
      await openDocket(device);
      await proxy.refuse();
      // Its board was shown, so the line says since when.
      await expect(sync(page)).toContainText("No connection since", { timeout: 20_000 });
      const p1 = (await newestLoad(page))!.page;
      proxy.replies = all("silence");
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

    "with no network and a silent worker, a test says so, and hiding and Reload are kept at once": async (device) => {
      const { page, proxy } = device;
      const withSilentWorker = (replies: Replies): Replies => (path) =>
        path === "/sw.js" ? { script: earlierWorker } : replies(path);
      proxy.replies = withSilentWorker(passAll);
      await openDocket(device);
      // Loaded with the worker there, as the loads after the first are.
      await reload(page);
      await page.evaluate(() => Object.defineProperty(navigator, "onLine", { get: () => false }));

      proxy.replies = withSilentWorker((path) => (path === "/api/board" ? "drop" : "pass"));

      await expect
        .poll(() => newestTests(page), { message: "the test of the run", timeout: 20_000 })
        .toEqual({ made: 1, offline: 1, worker: 0, other: 1, otherFirst: expect.any(Number) });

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

    "two tabs keep each other's loads": async (device) => {
      const { context, page, proxy } = device;
      await openDocket(device);
      // The first tab's own writes are done once it has been answered.
      await expect
        .poll(async () => (await newestLoad(page))?.answered, { message: "the first tab's first answer" })
        .toEqual(expect.any(Number));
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

    "storage that takes nothing costs only the earlier loads": async (device) => {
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

    "picks made on two kept pages each land once": async (device) => {
      const { page, proxy } = device;
      await ask(device, [
        ["Which port?", ["8080", "9090"]],
        ["Which title?", ["yes", "no"]],
      ]);
      await openDocket(device);
      await expect(page.locator("#card-c2")).toContainText("Which title?");
      await pressTab(page, "/work");
      proxy.replies = pageFiles("unfinished");
      const pick = async (card: string, option: string) => {
        await pressTab(page, "/");
        const picked = page.locator(`#card-${card}`);
        await picked.getByRole("button", { name: `${option} (suggested)` }).click();
        await expect(picked).toHaveAttribute("data-state", "answered, picked");
        await pressTab(page, "/work");
      };

      await reload(page);
      await expectNotWaitedFor(page);
      await pick("c1", "8080");
      await reload(page);
      await expectNotWaitedFor(page);
      await pick("c2", "yes");

      await pressTab(page, "/");
      await expect.poll(() => answeredInLog(device.server).length, { message: "both picks in docket's log" }).toBe(2);
      await expect(page.locator('[data-part="unsent"]'), "nothing left to send").toHaveCount(0);
      expect(answeredInLog(device.server).sort(), "each pick once").toEqual([
        ["c1", "8080"],
        ["c2", "yes"],
      ]);
    },

    "a reload that reaches docket brings the newest page": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/work");
      await device.restart(await restyled);
      proxy.replies = all({ after: 1000 });

      await reload(page);

      await expectChangedStyle(page);
      await expectServed(page, "worker");
    },

    "a page that takes longer than 3 s is not waited for": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/backlog");
      await device.restart(await restyled);
      proxy.replies = pageFiles({ after: 5000 });

      await reload(page);

      await expectNotWaitedFor(page);
      await expectEarlierStyle(page);
      await expect(newer(page)).toContainText("A newer version is ready.");
    },

    "a newer page that arrived too slowly is there at the next reload": async (device) => {
      const { page, proxy } = device;
      await openDocket(device);
      await device.restart(await restyled);
      proxy.replies = pageFiles({ after: 5000 });
      await reload(page);
      await expectNotWaitedFor(page);
      await expectEarlierStyle(page);
      await expectKept(device);

      await reload(page);

      await expectChangedStyle(page);
    },

    "a download that misses the 3 s is not given up for the next reload's": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/backlog");
      await device.restart(await restyled);
      proxy.replies = pageFiles({ after: 5000 });
      await reload(page);
      await expectEarlierStyle(page);

      // Shown 3 s from now, after the first reload's download has arrived and
      // before this one's has.
      await reload(page);

      await expectChangedStyle(page);
    },

    "an earlier download that hangs does not hold back the newer build": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/work");
      await device.restart(await restyled);
      proxy.replies = pageFiles("unfinished");
      await reload(page);
      await expectNotWaitedFor(page);
      await expectEarlierStyle(page);
      proxy.replies = pageFiles({ after: 5000 });
      await reload(page);
      await expectEarlierStyle(page);
      // Time for the hung download to be given up, 10 s after its last byte, and
      // for another to arrive 5 s later.
      await expectKept(device);

      await reload(page);

      await expectChangedStyle(page);
    },

    "a download that is still arriving is not given up": async (device) => {
      const { page, proxy } = device;
      await openDocket(device);
      await device.restart(await restyled);
      proxy.replies = pageFiles("in pieces");
      await reload(page);
      await expectNotWaitedFor(page);
      await expectEarlierStyle(page);
      // The last piece is sent 13 s after its request, and this reload took 3 s.
      await expectKept(device);
      // Only later requests hang: the replies under way are left to end.
      proxy.replies = pageFiles("silence");

      await reload(page);

      await expectNotWaitedFor(page);
      await expectChangedStyle(page);
    },

    "a reload turned away for an older download that succeeds still gets the newer build": async (device) => {
      const { page, proxy } = device;
      await openDocket(device);
      let asked = 0;
      const counted = (reply: Reply): Replies => (path) => {
        if (isPageFile(path)) asked++;
        return pageFiles(reply)(path);
      };
      proxy.replies = counted("in pieces");
      await reload(page);
      await expectEarlierStyle(page);
      await device.restart(await restyled);
      proxy.replies = counted({ after: 5000 });
      // Turned away: the first reload's download ends 7 s after this one shows.
      await reload(page);
      await expectEarlierStyle(page);
      // Those 7 s, then 5 s for the download that takes its place.
      await expectKept(device);

      await reload(page);

      await expectChangedStyle(page);
      // This reload took 3 s, in which a further download would have begun.
      expect(asked, "page files asked for: three reloads and one more download, three each").toBe(12);
    },

    "a late older download does not replace a newer kept page": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/backlog");
      proxy.replies = pageFiles("in pieces");
      await reload(page);
      await expectEarlierStyle(page);
      await device.restart(await restyled);
      proxy.replies = passAll;
      await reload(page);
      await expectChangedStyle(page);
      // Past the end of the first reload's download, 10 s from now.
      await page.waitForTimeout(13_000);
      await proxy.refuse();

      await reload(page);

      await expectChangedStyle(page);
    },

    "a finished late download leaves room for the next one": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/work");
      proxy.replies = pageFiles({ after: 4000 });
      await reload(page);
      // It ends 1 s after the page shows.
      await page.waitForTimeout(3_000);
      await device.restart(await restyled);
      await reload(page);
      await page.waitForTimeout(3_000);
      proxy.replies = pageFiles("silence");

      await reload(page);

      await expectChangedStyle(page);
    },

    "a build that arrives while another is being kept leaves a whole set": async (device) => {
      const { page, proxy } = device;
      const reply = await reloadHoldingA(device, "new Promise((done) => setTimeout(done, 6000))");
      await device.restart(await restyled);
      reply(passAll);
      await reload(page);
      // a's page is written 6 s after its reload began, 3 s or more ago.
      await page.waitForTimeout(7_000);
      await proxy.refuse();

      await reload(page);

      await expectChangedStyle(page);
    },

    "a write that never ends does not stop a later build being kept and shown": async (device) => {
      const { page } = device;
      const reply = await reloadHoldingA(device, "new Promise(() => {})");
      await device.restart(await restyled);
      reply(passAll);
      // The write of a is given 10 s, and began 3 s or more ago.
      await page.waitForTimeout(10_500);

      // The changed style shows that docket's page was not held back: the kept
      // one, handed out after 3 s, has the earlier style.
      await reload(page);

      await expectChangedStyle(page);
    },

    "a reply that names no build, as a sign-in page, is neither shown nor kept": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/backlog");
      proxy.replies = all("sign in");

      await reload(page);

      await expectDocketsPage(page);
      await proxy.refuse();
      await reload(page);
      await expectDocketsPage(page);
    },

    "a page that cannot be rewritten is shown as served and never kept": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/work");
      await device.restart(await restyled);
      proxy.replies = (path) => (addresses.includes(path) ? "respelled" : "pass");
      // Reloads, and reads the page id from the inline script of the HTML that
      // load got: the page's own script is gone once Elm has drawn.
      const reloadForId = async () => {
        const html = await (await reload(page))!.text();
        const id = html.match(/flags: \{ ?page: "([^"]+)"/)?.[1];
        expect(id, "a page id in the page's inline script").toBeDefined();
        return { html, id };
      };

      const served = await reloadForId();

      await expectChangedStyle(page);
      await expectCurrentTab(page, "/work");
      expect(served.html, "the page as served").toContain("flags: { page:");
      await proxy.refuse();
      const first = await reloadForId();
      await expectEarlierStyle(page);
      const second = await reloadForId();
      await expectEarlierStyle(page);
      expect(second.id, "each load has a page id of its own").not.toBe(first.id);
      // The page that could not be kept does not stop the next from being kept.
      await proxy.accept();
      proxy.replies = passAll;
      await reload(page);
      await expectChangedStyle(page);
      await proxy.refuse();
      await reload(page);
      await expectChangedStyle(page);
    },

    "a new worker's hung downloads do not block a pick": async (device) => {
      const { page, proxy, server } = device;
      await ask(device, [["Which port?", ["8080", "9090"]]]);
      await openDocket(device);
      const card = page.locator("#card-c1");
      await expect(card).toContainText("Which port?");
      const script = `${await (await page.request.get(`${server.url}/sw.js`)).text()}\n// changed\n`;
      const asked: string[] = [];
      proxy.replies = (path) => {
        if (path === "/sw.js") return { script };
        if (!isPageFile(path)) return "pass";
        asked.push(path);
        return "unfinished";
      };
      await reload(page);
      await expectNotWaitedFor(page);
      await expect(card).toContainText("Which port?");
      // The reload asks for each page file once: a second time is the install.
      await expect
        .poll(() => asked.length - new Set(asked).size, { message: "the new worker's install should ask for page files" })
        .toBeGreaterThan(0);

      await card.getByRole("button", { name: "8080 (suggested)" }).click();

      // Well before the hung downloads are given up, 10 s after their last byte,
      // which would free the connections they hold.
      await expect
        .poll(() => answeredInLog(server), { message: "the pick in docket's log", timeout: 4_000 })
        .toEqual([["c1", "8080"]]);
      await expect(page.locator('[data-part="unsent"]'), "nothing left to send").toHaveCount(0);
      expect(answeredInLog(server), "the pick once").toEqual([["c1", "8080"]]);
    },

    "docket's 4xx reply is shown as it is, and leaves the kept page in place": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/work");
      proxy.replies = all("unrewritten");

      await reload(page);

      await expect(page.locator("body")).toContainText("is not an address of this docket");
      await expect(bar(page)).toHaveCount(0);
      await proxy.refuse();
      await reload(page);
      await expectDocketsPage(page);
    },

    "/app.js alone answers 404: the kept page comes up and stays kept": fileRefused("/app.js", "/work"),

    "/style.css alone answers 404: the kept page comes up and stays kept": fileRefused("/style.css", "/backlog"),

    "one load never mixes the page files of two builds": async (device) => {
      const { page, proxy } = device;
      await openDocket(device, "/work");
      const reply = await page.request.get(`${device.server.url}/app.js`);
      const { "content-length": _, "transfer-encoding": __, ...headers } = reply.headers();
      const earlier = { headers, body: await reply.body() };
      await device.restart(await restyled);
      proxy.replies = (path) => (path === "/app.js" ? { held: earlier } : "pass");

      await reload(page);

      // The earlier page whole: its style, and the offer of the newer build.
      await expectEarlierStyle(page);
      await expect(newer(page)).toContainText("A newer version is ready.");
    },

    "the page kept is the last one that reached the device, also one that cannot say how it was served": async (
      device,
    ) => {
      const { page, proxy } = device;
      await openDocket(device, "/work");
      await device.restart(await restyled);
      proxy.replies = (path) => (addresses.includes(path) ? "unserved" : "pass");
      const handedOut = await (await reload(page))!.text();
      expect(handedOut, "the page handed out").not.toContain('served: "');
      await expectChangedStyle(page);
      proxy.replies = all("silence");

      await reload(page);

      await expectNotWaitedFor(page);
      await expectChangedStyle(page);
    },

    "docket started from the home screen comes up as after a reload": async (device) => {
      const { context, proxy } = device;
      await openDocket(device);
      await device.page.close();
      proxy.replies = all("bad gateway");
      const started = await context.newPage();

      // The manifest's start_url.
      await started.goto(`${proxy.url}/`, { timeout: 10_000 });

      await expectDocketsPage(started);
      await expectNoConnection(started);
    },

    "a report and the style guide show the browser's error, never the kept board page": async (device) => {
      const { page, proxy } = device;
      await openDocket(device);
      await proxy.refuse();

      for (const address of ["/?report=r1", "/_internal/style-guide/"]) {
        await expect(page.goto(`${proxy.url}${address}`, { timeout: 10_000 }), address).rejects.toThrow("net::ERR_");
        await expect(bar(page), address).toHaveCount(0);
      }
    },

    "a worker already installed takes up the new one with nothing for the owner to do": async (device) => {
      const { context, page, proxy } = device;
      proxy.replies = (path) => (path === "/sw.js" ? { script: earlierWorker } : "pass");
      await openDocket(device);
      // Late enough that each page first sees the worker it was loaded with.
      proxy.replies = (path) => (path === "/sw.js" ? { after: 1000 } : "pass");
      await context.addInitScript(() => {
        navigator.serviceWorker.getRegistration().then((found) => Object.assign(window, { loadedWith: found?.active }));
      });

      await page.goto(`${proxy.url}/`);

      await expect
        .poll(
          () =>
            page.evaluate(async () => {
              const { active } = await navigator.serviceWorker.ready;
              const { loadedWith } = window as unknown as { loadedWith?: ServiceWorker };
              return { another: !!loadedWith && active !== loadedWith, state: active?.state };
            }),
          { message: "the new worker should be active while the page stays open" },
        )
        .toEqual({ another: true, state: "activated" });
      await proxy.refuse();
      await reload(page);
      await expectDocketsPage(page);
    },
  };

  try {
    // Every step runs to its end, so that one failure hides no other.
    const names = Object.keys(steps);
    const results = await Promise.allSettled(
      names.map((name) => test.step(name, () => onDevice(browser, steps[name]))),
    );
    const failed = results.flatMap((result, i) =>
      result.status === "rejected" ? [`${names[i]}\n${result.reason?.message ?? result.reason}`] : [],
    );
    if (failed.length) throw new Error(`${failed.length} of ${names.length} steps failed\n\n${failed.join("\n\n")}`);
  } finally {
    rmSync(buildDir, { recursive: true, force: true });
  }
});
