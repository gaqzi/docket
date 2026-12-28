// That the priority you set, by key or by click, reaches bd and the log once,
// that the page shows it before docket has it, and that j and k move you.
// The cases: the Elm and Go tests of backlog.

import { test, expect } from "@playwright/test";
import { outOfReach } from "../helpers/connection";
import { linesInLog } from "../helpers/docket";
import { fontBead, loginBead, priorityUpdates, startWithProject } from "../helpers/project";
import { barBottom, frames, openedBead, restingY } from "../helpers/screen";
import {
  addRoomAround, bead, choicesOf, currentChoice, idOf, listedIds, openBacklog, priorityOf, titleOf, unsentOf,
  whileElsewhere, whileOn,
} from "./you";

test.describe("a bead's priority", () => {
  let docket: Awaited<ReturnType<typeof startWithProject>>;

  // al-1 is listed after al-2 until its priority is al-2's or above. al-3 is
  // al-1's child, so it stays below al-1 wherever al-1 goes.
  test.beforeEach(async () => {
    docket = await startWithProject([
      { ...loginBead, priority: 2 },
      { ...fontBead, priority: 1 },
      { ...loginBead, id: "al-3", title: "Check the logout", priority: 2, parent: "al-1" },
    ]);
  });

  test.afterEach(() => {
    docket?.stop();
  });

  const prioritizedInLog = () => linesInLog(docket.server, "bead.prioritized").map((line) => line.data);

  const priorityRequest = /\/api\/beads\/al-1\/priority(\?|$)/;

  test("you set a bead's priority by key", async ({ page, request }) => {
    let attempts = 0;
    let lose = () => {};
    const lost = new Promise<void>((done) => (lose = done));
    let release = () => {};
    const released = new Promise<void>((done) => (release = done));
    const resent: { status: number; body: unknown }[] = [];
    await page.context().route(priorityRequest, async (route) => {
      attempts += 1;
      if (attempts === 1) {
        // Held so that the mark is read before the server has the change.
        await lost;
        await route.fetch();
        await route.abort();
        return;
      }
      // Held so that the mark is read before the page hears of the change.
      await released;
      const response = await route.fetch();
      resent.push({ status: response.status(), body: await response.json() });
      await route.fulfill({ response });
    });
    await openBacklog(page, request, docket.server.url);
    const row = bead(page, "al-1");
    const priority = priorityOf(row);
    const unsent = unsentOf(row);
    const choices = choicesOf(row);
    await expect(listedIds(page)).toHaveText(["al-2", "al-1", "al-3"]);

    await test.step("you move between beads with j and k, and each scrolls into view", async () => {
      // Room over the beads so that they start below a 200 px window, and room
      // under them so that the page can scroll them above it.
      await page.setViewportSize({ width: 1000, height: 200 });
      await addRoomAround(page);
      await expect(row).not.toBeInViewport();

      await page.keyboard.press("j");
      await expect(whileOn(bead(page, "al-2"))).toHaveCount(1);
      await page.keyboard.press("j");
      await expect(whileOn(row)).toHaveCount(1);
      await expect(whileElsewhere(bead(page, "al-2"))).toHaveCount(1);
      await page.keyboard.press("k");
      await expect(whileOn(bead(page, "al-2"))).toHaveCount(1);
      await page.keyboard.press("j");
      await expect(whileOn(row)).toHaveCount(1);
      await expect(row).toBeInViewport({ ratio: 1 });
      const bottom = await barBottom(page);
      const top = (id: string) => bead(page, id).evaluate((el) => el.getBoundingClientRect().top);
      await expect
        .poll(() => top("al-1"), { message: "al-1 should clear the bar" })
        .toBeGreaterThanOrEqual(bottom - 0.5);

      const above = await bead(page, "al-2").evaluate((el) => {
        window.scrollBy(0, el.getBoundingClientRect().bottom + 10);
        return el.getBoundingClientRect().bottom;
      });
      expect(above, "al-2 should be above the window").toBeLessThanOrEqual(0);
      const from = await restingY(page, 10);
      await page.evaluate(() => {
        const seen: number[] = [];
        Object.assign(window, { seen });
        window.addEventListener("scroll", () => seen.push(window.scrollY));
      });
      await page.keyboard.press("k");

      await expect(whileOn(bead(page, "al-2"))).toHaveCount(1);
      await expect
        .poll(() => top("al-2"), { message: "al-2 should clear the bar" })
        .toBeGreaterThanOrEqual(bottom - 0.5);
      await expect(bead(page, "al-2")).toBeInViewport({ ratio: 1 });
      const to = await restingY(page);
      const seen = await page.evaluate(() => (window as unknown as { seen: number[] }).seen);
      expect(
        seen.filter((y) => y > Math.min(from, to) && y < Math.max(from, to)),
        "k should go straight to al-2, with no glide",
      ).toEqual([]);
      await page.keyboard.press("j");
      await expect(whileOn(row)).toHaveCount(1);
    });

    await test.step("you see a child indented under its parent, and j goes over it", async () => {
      const left = (id: string) =>
        bead(page, id)
          .getByRole("checkbox")
          .evaluate((el) => el.getBoundingClientRect().left);
      const indent = async () => (await left("al-3")) - (await left("al-1"));
      expect(await indent(), "al-3's checkbox, right of al-1's").toBeCloseTo(24, 0);
      for (const [width, px] of [[600, 16], [601, 24]]) {
        await page.setViewportSize({ width, height: 200 });
        expect(await indent(), `the indent in a window ${width} px wide`).toBeCloseTo(px, 0);
      }
      await page.setViewportSize({ width: 1000, height: 200 });

      await page.keyboard.press("j");
      await expect(whileOn(bead(page, "al-3"))).toHaveCount(1);
      await page.keyboard.press("k");
      await expect(whileOn(row)).toHaveCount(1);
    });

    await page.keyboard.press("p");

    await expect(choices.getByRole("button")).toHaveText(["0", "1", "2", "3", "4"]);
    await expect(currentChoice(row)).toHaveText(["2"]);

    await page.keyboard.press("1");

    await expect(choices).toHaveCount(0);
    await expect(priority).toHaveText("P1");
    await expect(unsent).toHaveText("Not sent yet");

    await test.step("a dropped connection still sets the priority once", async () => {
      lose();
      await expect.poll(() => attempts, { message: "the change should be sent again" }).toBe(2);
      await expect(unsent).toHaveText("Not sent yet");

      release();

      await expect(unsent).toHaveCount(0);
      expect(resent, "the server's reply to the resend").toEqual([{ status: 200, body: {} }]);
      expect(priorityUpdates(docket.alpha), "bd update ran once, in alpha").toEqual(["update --priority 1 -- al-1"]);
      expect(prioritizedInLog(), "one bead.prioritized line").toEqual([
        expect.objectContaining({ id: "al-1", project: docket.alpha, priority: 1 }),
      ]);
    });

    await test.step("you see the bead take its new place, with your focus", async () => {
      // Well under the 15 s between reads: the confirmed change itself moves it.
      await expect(listedIds(page)).toHaveText(["al-1", "al-3", "al-2"], { timeout: 2_000 });
      await expect(priority).toHaveText("P1");
      await expect(whileOn(row)).toHaveCount(1);
    });
  });

  test("you set a bead's priority by click", async ({ page, request }) => {
    let attempts = 0;
    page.on("request", (sent) => {
      if (priorityRequest.test(sent.url())) attempts += 1;
    });
    const bringBack = await outOfReach(page, priorityRequest);
    await openBacklog(page, request, docket.server.url);
    const row = bead(page, "al-1");
    const priority = priorityOf(row);
    const unsent = unsentOf(row);
    const choices = choicesOf(row);

    await test.step("you press a bead's row, and it takes your focus", async () => {
      await titleOf(row).click();
      await expect(whileOn(row)).toHaveCount(1);
    });

    await test.step("you press Enter or Space on choices a press opened, and they close with no change", async () => {
      for (const key of ["Enter", "Space"]) {
        await row.getByRole("button", { name: "P2", exact: true }).click();
        await expect(choices).toHaveCount(1);

        await page.keyboard.press(key);
        // The page draws on the next frame, after any press the key itself made.
        await frames(page, 2);

        await expect(choices, `the choices after ${key}`).toHaveCount(0);
        await expect(priority).toHaveText("P2");
        await expect(unsent).toHaveCount(0);
        expect(attempts, `changes sent after ${key}`).toBe(0);
      }
    });

    await test.step("you press the priority outside an opened bead, which closes it and shows the choices", async () => {
      const opened = openedBead(page);
      await idOf(bead(page, "al-2"), "al-2").click();
      await expect(opened).toHaveCount(1);

      await row.getByRole("button", { name: "P2", exact: true }).click();

      await expect(opened).toHaveCount(0);
      await expect(choices).toHaveCount(1);
    });

    await choices.getByRole("button", { name: "0", exact: true }).click();

    await expect(choices).toHaveCount(0);
    await expect(priority).toHaveText("P0");
    await expect(unsent).toHaveText("Not sent yet");

    await test.step("you reload before your change is sent, and it is kept and sent again", async () => {
      // A second attempt comes after a wait, long after the change is stored.
      await expect.poll(() => attempts, { message: "the change should be sent again" }).toBeGreaterThan(1);

      await page.reload();

      await expect(priority).toHaveText("P0");
      await expect(unsent).toHaveText("Not sent yet");
      expect(priorityUpdates(docket.alpha), "nothing has reached the server").toEqual([]);

      await bringBack();

      // The wait before the next attempt may have grown to several seconds.
      await expect(unsent).toHaveCount(0, { timeout: 15_000 });
      await expect(priority).toHaveText("P0");
      expect(priorityUpdates(docket.alpha), "bd update ran once, in alpha").toEqual(["update --priority 0 -- al-1"]);
      expect(prioritizedInLog(), "one bead.prioritized line").toEqual([
        expect.objectContaining({ id: "al-1", project: docket.alpha, priority: 0 }),
      ]);
    });
  });
});
