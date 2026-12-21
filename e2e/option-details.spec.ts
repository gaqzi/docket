// Browser tests of showing one option's details with Shift and its letter:
// the box under the card's options shows only that option's details, the same
// key again closes it, another letter switches it, an option without details
// opens nothing, and Shift+letter never picks. Which message each key gives
// for a model is an Elm unit test of cardKeyDecoder; these are the paths
// through a real page, with the server's refusal of a detail for an option
// the ask does not list.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

const portAsk = {
  question: "Which port?",
  options: ["8080", "9090", "7070"],
  recommendation: "8080",
  why: "It is the simplest.",
  details: [
    { title: "Why 7070", body: "Nothing else listens there.", option: "7070" },
    { title: "Why 8080", body: "The default.", option: "8080" },
    { title: "Today", body: "We use 4747." },
  ],
};

const titleAsk = {
  question: "Which title?",
  options: ["yes", "no"],
  recommendation: "yes",
  why: "It is the simplest.",
};

const shipAsk = {
  question: "Ship it?",
  options: ["yes", "no"],
  recommendation: "yes",
  why: "It is the simplest.",
  details: [{ title: "Why no", body: "It is safer.", option: "no" }],
};

const call = (source: string, asks: object[]) => ({
  session: "s1",
  project: "/work/shop",
  source,
  briefing: "the next step",
  asks,
});

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  for (const data of [
    call("story-1", [portAsk, titleAsk]),
    call("story-2", [shipAsk]),
  ]) {
    const posted = await request.post(`${server.url}/api/asks`, { data });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);
  }
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);
const box = (page: Page, card: string) =>
  place(page, card).locator(`#option-details-${card}`);
const boxes = (page: Page) => page.locator('[data-piece="option-details"]');
const answerPosts = (page: Page) => {
  const posts: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/answer"))
      posts.push(r.url());
  });
  return posts;
};

async function openOnFirstCard(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c3")).toContainText("Ship it?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
}

// A pick on c2 comes after any request an earlier key would have sent, so once
// it has landed, a pick of c1 by that key would show in the requests.
async function settle(page: Page, posts: string[]) {
  await page.keyboard.press("j");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("a");
  await expect(place(page, "c2")).toHaveAttribute(
    "data-state",
    "answered, picked",
  );
  expect(posts, "only the pick on c2 should reach the server").toHaveLength(1);
  expect(posts[0]).toContain("/api/cards/c2/answer");
}

test("Shift+C shows only the third option's details", async ({ page }) => {
  await openOnFirstCard(page);

  await page.keyboard.press("Shift+C");

  await expect(box(page, "c1")).toBeVisible();
  await expect(box(page, "c1").locator("h3")).toHaveText("7070");
  await expect(
    box(page, "c1").getByText("Why 7070", { exact: true }),
  ).toBeVisible();
  await expect(
    box(page, "c1").getByText("Nothing else listens there.", { exact: true }),
  ).toBeVisible();
  await expect(
    box(page, "c1").getByText("Why 8080", { exact: true }),
  ).toHaveCount(0);
  await expect(
    box(page, "c1").getByText("The default.", { exact: true }),
  ).toHaveCount(0);
  await expect(box(page, "c1").getByText("Today", { exact: true })).toHaveCount(
    0,
  );
  await expect(
    boxes(page),
    "only the focused card should show a box",
  ).toHaveCount(1);
});

test("Shift+C with Caps Lock on, a lower case c with Shift held, shows the box too", async ({
  page,
}) => {
  await openOnFirstCard(page);

  await page.evaluate(() =>
    document.body.dispatchEvent(
      new KeyboardEvent("keydown", { key: "c", shiftKey: true, bubbles: true }),
    ),
  );

  await expect(
    box(page, "c1").getByText("Why 7070", { exact: true }),
  ).toBeVisible();
  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
});

test("Shift+C again closes the box", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("Shift+C");
  await expect(box(page, "c1")).toBeVisible();

  await page.keyboard.press("Shift+C");

  await expect(boxes(page)).toHaveCount(0);
});

test("a second Shift+letter switches the box to that option's details", async ({
  page,
}) => {
  await openOnFirstCard(page);
  await page.keyboard.press("Shift+C");
  await expect(
    box(page, "c1").getByText("Why 7070", { exact: true }),
  ).toBeVisible();

  await page.keyboard.press("Shift+A");

  await expect(
    box(page, "c1").getByText("Why 8080", { exact: true }),
  ).toBeVisible();
  await expect(
    box(page, "c1").getByText("The default.", { exact: true }),
  ).toBeVisible();
  await expect(
    box(page, "c1").getByText("Why 7070", { exact: true }),
  ).toHaveCount(0);
  await expect(boxes(page)).toHaveCount(1);
});

test("Shift+B on an option without details opens nothing", async ({ page }) => {
  await openOnFirstCard(page);

  await page.keyboard.press("Shift+B");

  await expect(boxes(page)).toHaveCount(0);

  // Shift+D comes after Shift+B and does not touch the box, so once the details
  // are open, a box from Shift+B would have shown.
  await page.keyboard.press("Shift+D");

  await expect(place(page, "c1").locator("details[open]")).toHaveCount(3);
  await expect(boxes(page)).toHaveCount(0);
  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
});

test("Shift+C does not pick the option, and nothing is sent", async ({
  page,
}) => {
  const posts = answerPosts(page);
  await openOnFirstCard(page);

  await page.keyboard.press("Shift+C");
  await expect(box(page, "c1")).toBeVisible();

  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await settle(page, posts);
  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
});

test("a detail without an option stays in the card's details and Shift+D shows all", async ({
  page,
}) => {
  await openOnFirstCard(page);
  await page.keyboard.press("Shift+C");
  await expect(box(page, "c1")).toBeVisible();

  await page.keyboard.press("Shift+D");

  await expect(place(page, "c1").locator("details[open]")).toHaveCount(3);
  await expect(
    place(page, "c1").locator("details", { hasText: "Today" }),
  ).toHaveCount(1);
  await expect(
    place(page, "c1").locator("details", { hasText: "Why 8080" }),
  ).toHaveCount(1);
  await expect(
    place(page, "c1").locator("details", { hasText: "Why 7070" }),
  ).toHaveCount(1);
});

test("the box shows on an answered card", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("b");
  await expect(place(page, "c1")).toHaveAttribute(
    "data-state",
    "answered, picked",
  );
  await page.keyboard.press("k");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("Shift+C");

  await expect(
    box(page, "c1").getByText("Why 7070", { exact: true }),
  ).toBeVisible();
  await expect(place(page, "c1")).toHaveAttribute(
    "data-state",
    "answered, picked",
  );
});

test("the box shows on a parked card", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("p");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "parked");
  await page.keyboard.press("k");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("Shift+C");

  await expect(
    box(page, "c1").getByText("Why 7070", { exact: true }),
  ).toBeVisible();
  await expect(place(page, "c1")).toHaveAttribute("data-state", "parked");
});

test("the box shows on a card of a second source in the same stack, for that card only", async ({
  page,
}) => {
  await openOnFirstCard(page);
  await page.keyboard.press("j");
  await page.keyboard.press("j");
  await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("Shift+B");

  await expect(
    box(page, "c3").getByText("Why no", { exact: true }),
  ).toBeVisible();
  await expect(
    box(page, "c3").getByText("It is safer.", { exact: true }),
  ).toBeVisible();
  await expect(boxes(page)).toHaveCount(1);
  await expect(box(page, "c1")).toHaveCount(0);
});

test("a box stays open on a card when focus moves on", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("Shift+C");
  await expect(box(page, "c1")).toBeVisible();

  await page.keyboard.press("j");

  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await expect(
    box(page, "c1").getByText("Why 7070", { exact: true }),
  ).toBeVisible();
});

test("a detail for an option the ask does not list is refused with 400", async ({
  request,
}) => {
  const bad = {
    ...portAsk,
    details: [{ title: "Why 6060", body: "Nothing.", option: "6060" }],
  };

  const posted = await request.post(`${server.url}/api/asks`, {
    data: call("story-3", [bad]),
  });

  expect(posted.status(), "an unknown option should be refused").toBe(400);
  expect(await posted.json()).toEqual({
    error: "Ask 1 has a detail for an option it does not list.",
  });
});
