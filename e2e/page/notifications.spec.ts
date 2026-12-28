// Browser tests of notifications: turning them on, turning them off, a message
// shown and a notification pressed. They alone prove that the button reaches the
// browser's permission and push subscription and reaches docket, that
// "Notifying this device" holds across a docket restart and a
// reload, and that the service worker docket serves shows a message and answers
// a press by bringing docket forward, or opening it, that an open page on its
// Backlog tab then shows Threads, keeping a typed answer, for an ask, and that
// for a waiting session an open page shows Work and a closed one opens there.
//
// The browser's push subscription is stood in for in the page, so no push
// service is reached; a press is raised inside the worker, with the browser's
// focusing and opening of windows recorded there. The page is opened at
// docket.localhost, given with -host: the browser resolves it to this machine
// and takes it as a secure context. Notifications need the full Chromium, not
// the headless shell, which refuses the permission.
//
// Their cases are tested in web/tests (the button's states, where web push is
// missing, a refusal, changes not yet sent) and internal/server's go tests (the
// devices in the log, the message sent, a push service that fails or hangs, the
// names a device may be turned on at).

import { test, expect, BrowserContext, CDPSession, Page } from "@playwright/test";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { restartServer, Server, startServer } from "../helpers/docket";

test.use({ channel: "chromium" });

const host = "docket.localhost";

let server: Server;
let logDir: string;
let origin: string;

const flags = ["-host", host];
// The log is outside the server's own directory, which its stop removes.
const logPath = () => join(logDir, "log.jsonl");

test.beforeEach(async ({ context }) => {
  logDir = mkdtempSync(join(tmpdir(), "docket-notify-"));
  server = await startServer(flags, logPath());
  origin = `http://${host}:${new URL(server.url).port}`;
  await context.grantPermissions(["notifications"], { origin });
  await context.addInitScript(standInForPush);
});

test.afterEach(() => {
  server?.stop();
  rmSync(logDir, { recursive: true, force: true });
});

// Where the stand-in keeps the browser's subscription, so a reload finds it.
const kept = "test.push-subscription";

// Runs in the page before its scripts. The keys are the receiver's of the
// example in RFC 8291, appendix A.
function standInForPush() {
  const key = "test.push-subscription";
  const held = () => {
    const stored = localStorage.getItem(key);
    if (!stored) return null;
    const json = JSON.parse(stored);
    return {
      endpoint: json.endpoint,
      expirationTime: null,
      toJSON: () => json,
      unsubscribe: async () => {
        localStorage.removeItem(key);
        return true;
      },
    } as unknown as PushSubscription;
  };
  PushManager.prototype.getSubscription = async () => held();
  PushManager.prototype.subscribe = async (options?: PushSubscriptionOptionsInit) => {
    // As the browser does: the held subscription, while one is held.
    const current = held();
    if (current) return current;
    const given = options?.applicationServerKey;
    const length =
      typeof given === "string"
        ? atob(given.replace(/-/g, "+").replace(/_/g, "/")).length
        : given?.byteLength;
    // As the browser does: only messages that are shown, signed by a P-256 key.
    if (!options?.userVisibleOnly || length !== 65) {
      throw new DOMException("the subscription's options are refused", "NotAllowedError");
    }
    localStorage.setItem(
      key,
      JSON.stringify({
        endpoint: `https://push.invalid/device/${crypto.randomUUID()}`,
        expirationTime: null,
        keys: {
          p256dh:
            "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
          auth: "BTBZMqHH6r4Tts7J_aSIgg",
        },
      }),
    );
    return held()!;
  };
}

const heading = (page: Page) => page.locator('[data-piece="masthead"]');
const off = (page: Page) => heading(page).getByRole("button", { name: "Notify me", exact: true });
const on = (page: Page) =>
  heading(page).getByRole("button", { name: "Notifying this device", exact: true });

const subscriptionIn = (page: Page) => page.evaluate((key) => localStorage.getItem(key), kept);

// Presses the button and waits until docket has confirmed the change and the
// page no longer keeps it.
async function pressAndConfirm(page: Page, button: ReturnType<typeof off>) {
  const answered = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === "/api/notifications" &&
      response.request().method() === "POST",
    { timeout: 10_000 },
  );
  await button.click();
  expect((await answered).status(), "POST /api/notifications should succeed").toBe(200);
  await expect
    .poll(() => page.evaluate(() => JSON.parse(localStorage.getItem("docket.unsent") ?? "[]")), {
      message: "the change should leave the unsent ones",
    })
    .toEqual([]);
}

async function turnOn(page: Page) {
  await page.goto(`${origin}/`);
  await pressAndConfirm(page, off(page));
  await expect(on(page)).toBeVisible();
}

// A push service's part: hands a message to the page's service worker, through
// the developer tools protocol. Call before the page loads. The message's
// function returns once the worker has shown it: Chromium drops a notification
// whose list is read while it is still being shown.
async function pusherTo(context: BrowserContext, page: Page) {
  const devtools: CDPSession = await context.newCDPSession(page);
  let registrationId = "";
  devtools.on("ServiceWorker.workerRegistrationUpdated", ({ registrations }) => {
    for (const registration of registrations) {
      if (!registration.isDeleted) registrationId = registration.registrationId;
    }
  });
  await devtools.send("ServiceWorker.enable");
  return async (message: { title: string; body: string; screen?: string }) => {
    await expect
      .poll(() => registrationId, { message: "the page should have a service worker" })
      .not.toBe("");
    const [worker] = context.serviceWorkers();
    await worker.evaluate(() => {
      const scope = self as any;
      const show = scope.registration.showNotification.bind(scope.registration);
      scope.shown = new Promise((done) => {
        scope.registration.showNotification = (...given: unknown[]) => {
          const showing = show(...given);
          done(showing);
          return showing;
        };
      });
    });
    await devtools.send("ServiceWorker.deliverPushMessage", {
      origin,
      registrationId,
      data: JSON.stringify(message),
    });
    await worker.evaluate(() => (self as any).shown);
  };
}

const shown = (page: Page) =>
  page.evaluate(async () => {
    const registration = await navigator.serviceWorker.ready;
    const notifications = await registration.getNotifications();
    return notifications.map(({ title, body }) => ({ title, body }));
  });

// Presses the notification with the title inside the service worker, and
// returns what the worker then asked of the browser's windows. A raised event
// may not extend its own life or move windows, so both are recorded instead.
async function press(context: BrowserContext, title: string) {
  const [worker] = context.serviceWorkers();
  return worker.evaluate(async (wanted) => {
    const scope = self as any;
    const asked: [string, string][] = [];
    const waited: Promise<unknown>[] = [];
    scope.clients.openWindow = async (url: string) => {
      asked.push(["open", new URL(url, scope.location.href).href]);
      return null;
    };
    scope.WindowClient.prototype.focus = async function (this: { url: string }) {
      asked.push(["focus", this.url]);
      return this;
    };
    const notifications = await scope.registration.getNotifications();
    const notification = notifications.find((n: { title: string }) => n.title === wanted);
    const event = new scope.NotificationEvent("notificationclick", { notification });
    Object.defineProperty(event, "waitUntil", {
      value: (promise: Promise<unknown>) => waited.push(promise),
    });
    scope.dispatchEvent(event);
    await Promise.all(waited);
    return asked;
  }, title);
}

test("notifications are turned on and stay on", async ({ page, browser }) => {
  await test.step("pressing Notify me turns them on, also after a restart and a reload", async () => {
    await turnOn(page);
    await expect(off(page)).toHaveCount(0);

    server.stop();
    await expect
      .poll(
        () =>
          fetch(`${server.url}/app.js`).then(
            () => "up",
            () => "down",
          ),
        { message: "the first server should free its port" },
      )
      .toBe("down");
    server = await restartServer(server.url, flags, logPath());
    await page.reload();

    await expect(on(page)).toBeVisible();
  });

  await test.step("a subscription docket has forgotten gives way to a new address", async () => {
    // The browser holds an address docket does not list.
    const forgotten = "https://push.invalid/device/forgotten";
    await page.evaluate(
      ([key, endpoint]) => {
        const subscription = JSON.parse(localStorage.getItem(key)!);
        localStorage.setItem(key, JSON.stringify({ ...subscription, endpoint }));
      },
      [kept, forgotten],
    );
    await page.reload();
    const posted = page.waitForRequest(
      (request) =>
        new URL(request.url()).pathname === "/api/notifications" && request.method() === "POST",
    );

    await pressAndConfirm(page, off(page));

    expect((await posted).postDataJSON().subscription.endpoint).not.toBe(forgotten);
  });

  await test.step("a refused permission is said in place of the button", async () => {
    const context = await browser.newContext();
    await context.addInitScript(standInForPush);
    await context.addInitScript(() => {
      let permission: NotificationPermission = "default";
      Object.defineProperty(Notification, "permission", { get: () => permission });
      Notification.requestPermission = async () => (permission = "denied");
    });
    const refusing = await context.newPage();
    await refusing.goto(`${origin}/`);

    await off(refusing).click();

    await expect(heading(refusing)).toContainText(
      "Notifications are blocked for docket in this browser",
    );
    await expect(off(refusing)).toHaveCount(0);
    await context.close();
  });
});

test("pressing Notifying this device turns notifications off", async ({ page }) => {
  await turnOn(page);
  const subscription = await subscriptionIn(page);

  await pressAndConfirm(page, on(page));

  await expect(off(page)).toBeVisible();
  expect(await subscriptionIn(page), "the browser's subscription should be ended").toBeNull();
  // With the ended subscription put back, only docket's forgetting it keeps the
  // button off.
  await page.evaluate(([key, value]) => localStorage.setItem(key, value), [kept, subscription!]);
  await page.reload();
  await expect(off(page)).toBeVisible();
});

test("a message that reaches the phone is shown", async ({ page, context }) => {
  const deliver = await pusherTo(context, page);
  await turnOn(page);

  await deliver({ title: "1 thread from dk-1", body: "Which port?" });

  await expect.poll(() => shown(page)).toEqual([{ title: "1 thread from dk-1", body: "Which port?" }]);
});

test("a pressed notification leads to docket", async ({ page, context }) => {
  const deliver = await pusherTo(context, page);
  await turnOn(page);
  const tabs = page.locator('[data-piece="tabs"]');
  // An ask's message names no screen.
  const arrive = async (title: string, screen?: string) => {
    await deliver({ title, body: "Which port?", screen });
    await expect.poll(async () => (await shown(page)).map((n) => n.title)).toContain(title);
  };

  await test.step("docket is brought forward when it is open", async () => {
    await arrive("1 thread from dk-1");

    expect(await press(context, "1 thread from dk-1")).toEqual([["focus", `${origin}/`]]);
  });

  await test.step("a window on Backlog is brought forward showing Threads", async () => {
    const posted = await page.request.post(`${server.url}/api/asks`, {
      data: {
        session: "s1",
        project: "/work/shop",
        source: "story-1",
        kind: "story",
        briefing: "the next step",
        asks: [
          {
            question: "Which port?",
            options: ["8080", "9090"],
            recommendation: "8080",
            why: "It is the simplest.",
          },
        ],
      },
    });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);
    const field = page.locator("#card-c1").getByRole("textbox");
    await field.fill("4747");
    await tabs.getByRole("link", { name: /^Backlog( \(\d+ ready\))?$/ }).click();
    await expect(page).toHaveURL(`${origin}/backlog`);
    await arrive("1 thread from dk-3");

    const asked = await press(context, "1 thread from dk-3");

    expect(asked.map(([what]) => what)).toEqual(["focus"]);
    await expect(page).toHaveURL(`${origin}/`);
    await expect(tabs.locator('a[aria-current="page"]')).toHaveText(/^Threads/);
    await expect(field).toHaveValue("4747");
  });

  await test.step("a waiting session's notification brings docket forward showing Work", async () => {
    await arrive("Fix fonts is waiting for you", "work");

    const asked = await press(context, "Fix fonts is waiting for you");

    expect(asked.map(([what]) => what)).toEqual(["focus"]);
    await expect(page).toHaveURL(`${origin}/work`);
    await expect(tabs.locator('a[aria-current="page"]')).toHaveText(/^Work/);
  });

  await test.step("docket not open is opened at /, or at /work for a waiting session", async () => {
    await arrive("1 thread from dk-2");
    await arrive("Fix tabs is waiting for you", "work");
    // One that an older worker showed has no data.
    const older = "1 thread from dk-4";
    const [worker] = context.serviceWorkers();
    await worker.evaluate(
      (title) => (self as any).registration.showNotification(title, { body: "Which port?" }),
      older,
    );
    await expect.poll(async () => (await shown(page)).map((n) => n.title)).toContain(older);
    await page.close();

    expect(await press(context, "1 thread from dk-2")).toEqual([["open", `${origin}/`]]);
    expect(await press(context, "Fix tabs is waiting for you")).toEqual([
      ["open", `${origin}/work`],
    ]);
    expect(await press(context, older)).toEqual([["open", `${origin}/`]]);
  });
});
