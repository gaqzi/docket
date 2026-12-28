// Which page the worker keeps and shows: the newest whole one that reached the
// device, whatever is slow, hangs or is refused on the way.
// The cases: the Elm and Go tests of connection.

import { test, expect, type Page } from "@playwright/test";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
  addresses,
  everything,
  isPageFile,
  pageFiles,
  passAll,
  runSideBySide,
  type Device,
  type Replies,
  type Reply,
} from "../helpers/connection";
import { buildRestyled } from "../helpers/docket";
import { bar, currentSection, newerLine, sectionNames, syncLine } from "../helpers/screen";
import { session } from "../helpers/session";
import { notSentLine, pick, thread } from "../threads/you";
import {
  answeredInLog,
  earlierWorker,
  firstByteAfter,
  keptBuild,
  newestServed,
  noConnection,
  openDocket,
  reload,
  servedBuild,
} from "./you";

const heading = (page: Page) => bar(page).locator("h1");

// The page was handed out without a long wait for docket: docket's limit is 3 s.
async function expectNotWaitedFor(page: Page) {
  expect(await firstByteAfter(page), "ms from the load's start to the page's first byte").toBeLessThan(4000);
}

// Docket's page, with its style: only style.css fixes the bar.
async function expectDocketsPage(page: Page) {
  await expect(bar(page), "docket's page should be shown, with its style").toHaveCSS("position", "fixed");
}

async function expectNoConnection(page: Page) {
  await expect(syncLine(page)).toHaveText(noConnection, { useInnerText: true, timeout: 20_000 });
}

const expectCurrentSection = (page: Page, address: string) =>
  expect(currentSection(page)).toHaveText(new RegExp(`^${sectionNames[address]}`));

const expectServed = (page: Page, served: string) =>
  expect.poll(() => newestServed(page), { message: "how the newest load was served" }).toBe(served);

// Waits until the kept page is of the build docket now serves.
const expectKept = async ({ page, server }: Device) => {
  const build = await servedBuild(server);
  expect(build, "docket names its build").toBeTruthy();
  await expect
    .poll(() => keptBuild(page), { message: "the newer build should be kept", timeout: 20_000, intervals: [100] })
    .toBe(build);
};

const expectEarlierStyle = async (page: Page) => {
  await expectDocketsPage(page);
  await expect(heading(page), "the earlier style").toHaveCSS("letter-spacing", "normal");
};

const expectChangedStyle = async (page: Page) => {
  await expectDocketsPage(page);
  await expect(heading(page), "the changed style").toHaveCSS("letter-spacing", "7px");
};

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

test("the newest whole page is the one kept", { tag: "@long" }, async ({ browser }) => {
  const buildDir = mkdtempSync(join(tmpdir(), "docket-offline-"));
  const restyled = buildRestyled(buildDir);
  // The steps that need it report a failed build.
  restyled.catch(() => {});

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

  try {
    await runSideBySide(browser, {
      "you reload and docket replies: you get the newest page": async (device) => {
        const { page, proxy } = device;
        await openDocket(device, "/work");
        await device.restart(await restyled);
        proxy.replies = everything({ after: 1000 });

        await reload(page);

        await expectChangedStyle(page);
        await expectServed(page, "worker");
      },

      "the page takes longer than 3 s: you get the kept page and hear that a newer version is ready": async (device) => {
        const { page, proxy } = device;
        await openDocket(device, "/backlog");
        await device.restart(await restyled);
        proxy.replies = pageFiles({ after: 5000 });

        await reload(page);

        await expectNotWaitedFor(page);
        await expectEarlierStyle(page);
        await expect(newerLine(page)).toContainText("A newer version is ready.");
      },

      "a newer page arrives too slowly: you get it at your next reload": async (device) => {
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

      "you reload again while a late download is under way: you get the newer page": async (device) => {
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

      "an earlier download hangs: you still get the newer build": async (device) => {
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

      "a download is still arriving, however slowly: you get its page at a later reload": async (device) => {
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

      "you reload while an older download runs, and it succeeds: you still get the newer build": async (device) => {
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
        // Such a reload costs one more download, not a chain of them.
        // This reload took 3 s, in which a further download would have begun.
        expect(asked, "page files asked for: three reloads and one more download, three each").toBe(12);
      },

      "an older download ends late: you keep the newer page": async (device) => {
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

      "a late download has ended: the next one brings you the newer page": async (device) => {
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

      "a build arrives while another is being kept: you get its page whole": async (device) => {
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

      "a write never ends: you still get a later build": async (device) => {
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

      "a sign-in page answers, naming no build: you never see it, and it is not kept": async (device) => {
        const { page, proxy } = device;
        await openDocket(device, "/backlog");
        proxy.replies = everything("sign in");

        await reload(page);

        await expectDocketsPage(page);
        await proxy.refuse();
        await reload(page);
        await expectDocketsPage(page);
      },

      "the worker cannot rewrite the page: you see it as served, and it is never kept": async (device) => {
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
        await expectCurrentSection(page, "/work");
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

      "a new worker's downloads hang: your pick is still sent": async (device) => {
        const { page, proxy, server } = device;
        await session(server.url, "s1", "/work/shop").asks([{ question: "Which port?", options: ["8080", "9090"] }]);
        await openDocket(device);
        const port = thread(page, "Which port?");
        await expect(port).toContainText("Which port?");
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
        await expect(port).toContainText("Which port?");
        // The reload asks for each page file once: a second time is the install.
        await expect
          .poll(() => asked.length - new Set(asked).size, { message: "the new worker's install should ask for page files" })
          .toBeGreaterThan(0);

        await pick(port, "8080 (suggested)");

        // Well before the hung downloads are given up, 10 s after their last byte,
        // which would free the connections they hold.
        await expect
          .poll(() => answeredInLog(server), { message: "the pick in docket's log", timeout: 4_000 })
          .toEqual([["c1", "8080"]]);
        await expect(notSentLine(page.locator("body")), "nothing left to send").toHaveCount(0);
        expect(answeredInLog(server), "the pick once").toEqual([["c1", "8080"]]);
      },

      "docket answers 4xx: you see its reply, and the kept page stays": async (device) => {
        const { page, proxy } = device;
        await openDocket(device, "/work");
        proxy.replies = everything("unrewritten");

        await reload(page);

        await expect(page.locator("body")).toContainText("is not an address of this docket");
        await expect(bar(page)).toHaveCount(0);
        await proxy.refuse();
        await reload(page);
        await expectDocketsPage(page);
      },

      "/app.js alone answers 404: the kept page comes up and stays kept": fileRefused("/app.js", "/work"),

      "/style.css alone answers 404: the kept page comes up and stays kept": fileRefused("/style.css", "/backlog"),

      "a file of an earlier build arrives: you never get a page mixed of two builds": async (device) => {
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
        await expect(newerLine(page)).toContainText("A newer version is ready.");
      },

      "a page cannot say how it was served: you see it, and it is the one kept": async (
        device,
      ) => {
        const { page, proxy } = device;
        await openDocket(device, "/work");
        await device.restart(await restyled);
        proxy.replies = (path) => (addresses.includes(path) ? "unserved" : "pass");
        const handedOut = await (await reload(page))!.text();
        expect(handedOut, "the page handed out").not.toContain('served: "');
        await expectChangedStyle(page);
        proxy.replies = everything("silence");

        await reload(page);

        await expectNotWaitedFor(page);
        await expectChangedStyle(page);
      },

      "you start docket from the home screen while it answers 502: the page comes up as after a reload": async (device) => {
        const { context, proxy } = device;
        await openDocket(device);
        await device.page.close();
        proxy.replies = everything("bad gateway");
        const started = await context.newPage();

        // The manifest's start_url.
        await started.goto(`${proxy.url}/`, { timeout: 10_000 });

        await expectDocketsPage(started);
        await expectNoConnection(started);
      },

      "connections refused, on a report or the style guide: you see the browser's error, never the kept page": async (device) => {
        const { page, proxy } = device;
        await openDocket(device);
        await proxy.refuse();

        for (const address of ["/?report=r1", "/_internal/style-guide/"]) {
          await expect(page.goto(`${proxy.url}${address}`, { timeout: 10_000 }), address).rejects.toThrow("net::ERR_");
          await expect(bar(page), address).toHaveCount(0);
        }
      },

      "an earlier worker is installed: the new one takes over with nothing for you to do": async (device) => {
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
    });
  } finally {
    rmSync(buildDir, { recursive: true, force: true });
  }
});
