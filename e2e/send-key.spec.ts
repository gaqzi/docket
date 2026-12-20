// Browser tests of sending the focused card's stack with Shift+S: only that
// session's answered cards go, as the Send button does, no card is focused
// afterwards, and s alone, Shift+S with nothing answered, in a field or with
// Ctrl held send nothing. Which message each key gives for a model is an Elm
// unit test of cardKeyDecoder; these are the paths through a real page.

import { test, expect, Page, APIRequestContext } from "@playwright/test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

async function post(request: APIRequestContext, data: object) {
  const posted = await request.post(`${server.url}/api/asks`, { data });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
}

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  await post(request, {
    session: "s1",
    project: "/work/shop",
    source: "story-1",
    briefing: "the next step",
    asks: [
      {
        question: "Which port?",
        options: ["8080", "9090"],
        recommendation: "8080",
        why: "It is the simplest.",
      },
      {
        question: "Which title?",
        options: ["yes", "no"],
        recommendation: "yes",
        why: "It is the simplest.",
      },
    ],
  });
  await post(request, {
    session: "s2",
    project: "/work/blog",
    source: "post-7",
    briefing: "the post",
    asks: [
      {
        question: "Ship it?",
        options: ["yes", "no"],
        recommendation: "yes",
        why: "It is the simplest.",
      },
    ],
  });
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

const field = (page: Page, card: string) => place(page, card).getByRole("textbox");

// Records the answer of every POST /api/undo and every send the page makes.
function record(page: Page) {
  const undos: number[] = [];
  const sends: string[] = [];
  page.on("response", (r) => {
    if (r.request().method() !== "POST") return;
    if (r.url().includes("/api/undo")) undos.push(r.status());
    if (r.url().endsWith("/send")) sends.push(r.url());
  });
  return { undos, sends };
}

async function claim(request: APIRequestContext, session: string) {
  return request.post(`${server.url}/api/sessions/${session}/claim`);
}

// Opens the page, moves to c1 and picks 8080, which moves on to c2.
async function answeredFirst(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c3")).toContainText("Ship it?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("a");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
}

// A pick on c3 comes after any request an earlier key would have sent, so
// once it has landed a send by that key would show.
async function settle(page: Page) {
  await page.keyboard.press("l");
  await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("a");
  await expect(place(page, "c3")).toHaveAttribute("data-state", "answered, picked");
}

test("Shift+S sends the focused card's stack only", async ({ page, request }) => {
  await answeredFirst(page);
  await page.keyboard.press("l");
  await expect(place(page, "c3")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("a");
  await expect(place(page, "c3")).toHaveAttribute("data-state", "answered, picked");
  await page.keyboard.press("h");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("Shift+S");

  await expect(place(page, "c1")).toHaveCount(0);
  const claimed = await claim(request, "s1");
  expect(claimed.status(), "s1's claim should return the batch").toBe(200);
  expect((await claimed.json()).text).toBe("c1: 8080\n");
  const other = await claim(request, "s2");
  expect(other.status(), "s2 should have nothing sent").toBe(204);
  await expect(place(page, "c3")).toHaveAttribute("data-state", "answered, picked");
});

test("after Shift+S no card is focused and Start here marks the next card", async ({ page }) => {
  await answeredFirst(page);

  await page.keyboard.press("Shift+S");

  await expect(place(page, "c1")).toHaveCount(0);
  await expect(place(page, "c2")).not.toHaveAttribute("data-place", "focused");
  await expect(place(page, "c2").locator("[data-part=tag]")).toHaveText("Start here");
});

test("s alone sends nothing", async ({ page, request }) => {
  const { sends } = record(page);
  await answeredFirst(page);

  await page.keyboard.press("s");
  await settle(page);

  expect(sends, "s should send nothing").toEqual([]);
  expect((await claim(request, "s1")).status(), "s1 should have nothing sent").toBe(204);
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "open");
});

test("Shift+S with nothing answered sends nothing", async ({ page, request }) => {
  const { sends } = record(page);
  await answeredFirst(page);
  await page.keyboard.press("u");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");

  await page.keyboard.press("Shift+S");
  await settle(page);

  expect(sends, "Shift+S should send nothing").toEqual([]);
  expect((await claim(request, "s1")).status(), "s1 should have nothing sent").toBe(204);
  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
});

test("Shift+S on a stack with only a parked card sends nothing", async ({ page, request }) => {
  const { sends } = record(page);
  await page.goto(`${server.url}/`);
  await expect(place(page, "c3")).toContainText("Ship it?");
  await page.keyboard.press("j");
  await page.keyboard.press("p");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "parked");

  await page.keyboard.press("Shift+S");
  await settle(page);

  expect(sends, "Shift+S should send nothing").toEqual([]);
  expect((await claim(request, "s1")).status(), "s1 should have nothing sent").toBe(204);
});

test("Shift+S on a parked card sends the answered cards of its stack", async ({ page, request }) => {
  await answeredFirst(page);
  await page.keyboard.press("p");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "parked");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("Shift+S");

  await expect(place(page, "c1")).toHaveCount(0);
  const claimed = await claim(request, "s1");
  expect(claimed.status(), "s1's claim should return the batch").toBe(200);
  expect((await claimed.json()).text).toBe("c1: 8080\n");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "parked");
});

test("Shift+S on a stack of two sources sends both sources' answers", async ({ page, request }) => {
  await post(request, {
    session: "s1",
    project: "/work/shop",
    source: "story-2",
    briefing: "the step after",
    asks: [
      {
        question: "Which size?",
        options: ["small", "large"],
        recommendation: "small",
        why: "It is the simplest.",
      },
    ],
  });
  await page.goto(`${server.url}/`);
  const size = page.locator("[id^=card-]", { hasText: "Which size?" });
  await expect(size).toBeVisible();
  await page.keyboard.press("j");
  await page.keyboard.press("a");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("j");
  await expect(size).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("a");
  await expect(size).toHaveAttribute("data-state", "answered, picked");
  await page.keyboard.press("k");
  await page.keyboard.press("k");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("Shift+S");

  await expect(place(page, "c1")).toHaveCount(0);
  await expect(size).toHaveCount(0);
  const claimed = await claim(request, "s1");
  expect(claimed.status(), "s1's claim should return the batch").toBe(200);
  expect((await claimed.json()).text).toBe("c1: 8080\nc4: small\n");
  expect((await claim(request, "s2")).status(), "s2 should have nothing sent").toBe(204);
});

test("u does not undo a stack sent with Shift+S", async ({ page }) => {
  const { undos } = record(page);
  await answeredFirst(page);
  await page.keyboard.press("Shift+S");
  await expect(place(page, "c1")).toHaveCount(0);

  await page.keyboard.press("u");

  // A pick on c2 comes after the request u sent, so once it has landed, an
  // undo of c1 would show in the log or on the board.
  await page.keyboard.press("j");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("a");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, picked");
  expect(undos, "u should ask the server once and be refused").toEqual([409]);
  await expect(place(page, "c1")).toHaveCount(0);
  expect(readFileSync(join(server.dir, "log.jsonl"), "utf8")).not.toContain("card.undone");
});

test("S typed in a field is not a send", async ({ page, request }) => {
  const { sends } = record(page);
  await answeredFirst(page);
  await page.keyboard.press("t");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "typing");

  await page.keyboard.type("S");

  await expect(field(page, "c2")).toHaveValue("S");
  // Enter answers c2, which comes after any request the S would have sent.
  await page.keyboard.press("Enter");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, typed");
  expect(sends, "no send should reach the server").toEqual([]);
  expect((await claim(request, "s1")).status(), "s1 should have nothing sent").toBe(204);
});

test("Ctrl+Shift+S is not a send", async ({ page, request }) => {
  const { sends } = record(page);
  await answeredFirst(page);

  await page.keyboard.press("Control+Shift+S");
  await settle(page);

  expect(sends, "no send should reach the server").toEqual([]);
  expect((await claim(request, "s1")).status(), "s1 should have nothing sent").toBe(204);
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
});
