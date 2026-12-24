// Browser tests of the style guide page and the reporter's pieces: the guide
// paints each piece from the palette in the dark and the light scheme, with
// the layout only a browser shows, and the board's report button and box sit
// at their fixed places, the button opaque and the same as the guide's sample.
// They alone prove those computed styles. What the guide holds, its text, the
// key list, the keys hint and the rendered text are elm-test rows
// (GuideTest.elm); the palette's variables and their values are go tests
// (internal/server/styleguide_test.go); filing a report and the notice's
// fixed place are reporter.spec.ts.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "./server";

let server: Server;

test.beforeAll(async () => {
  server = await startServer();
});

test.afterAll(() => {
  server?.stop();
});

const palettes = {
  dark: {
    boardGround: "rgb(63, 63, 63)",
    cardGround: "rgb(63, 63, 63)",
    fieldGround: "rgb(63, 63, 63)",
    ink: "rgb(220, 220, 204)",
    muted: "rgb(159, 159, 143)",
    rule: "rgb(95, 95, 95)",
    activeBar: "rgb(240, 223, 175)",
    pickedGround: "rgb(140, 208, 211)",
    pickedInk: "rgb(43, 43, 43)",
    sendGround: "rgb(220, 220, 204)",
    sendInk: "rgb(63, 63, 63)",
    errorInk: "rgb(204, 147, 147)",
  },
  light: {
    boardGround: "rgb(238, 238, 238)",
    cardGround: "rgb(246, 246, 244)",
    fieldGround: "rgb(246, 246, 244)",
    ink: "rgb(17, 17, 17)",
    muted: "rgb(107, 107, 102)",
    rule: "rgb(216, 216, 212)",
    activeBar: "rgb(17, 17, 17)",
    pickedGround: "rgb(17, 17, 17)",
    pickedInk: "rgb(246, 246, 244)",
    sendGround: "rgb(17, 17, 17)",
    sendInk: "rgb(238, 238, 238)",
    errorInk: "rgb(192, 40, 28)",
  },
};

const none = "rgba(0, 0, 0, 0)";

// A step that runs its checks in the dark scheme and then the light one.
async function piece(
  page: Page,
  name: string,
  check: (colours: (typeof palettes)["dark"]) => Promise<void>,
) {
  await test.step(name, async () => {
    for (const scheme of ["dark", "light"] as const) {
      await test.step(scheme, async () => {
        await page.emulateMedia({ colorScheme: scheme });

        await check(palettes[scheme]);
      });
    }
  });
}

const figure = (page: Page, name: string) =>
  page
    .locator("figure")
    .filter({ has: page.locator("figcaption", { hasText: new RegExp(`^${name}$`) }) });

test("the guide paints its pieces from the palette", async ({ page }) => {
  await page.goto(`${server.url}/_internal/style-guide/`);

  await piece(page, "the parked card", async ({ muted }) => {
    const card = figure(page, "parked").locator('[data-piece="card"][data-state="parked"]');
    await expect(card).toBeVisible();
    await expect(card.locator('[data-part="tag"]')).toHaveText("parked");
    await expect(card.locator('[data-part="question"]')).toHaveCSS("color", muted);
  });

  await piece(page, "the stack", async ({ activeBar, muted, rule }) => {
    const inactive = figure(page, "inactive").locator('[data-piece="stack"]');
    await expect(inactive).toHaveCSS("border-top-color", rule);
    await expect(inactive).toHaveCSS("border-top-width", "8px");

    const active = figure(page, "active").locator('[data-piece="stack"]');
    await expect(active).toHaveCSS("border-top-color", activeBar);
    const label = active.locator('[data-part="active-label"]');
    await expect(label).toHaveCSS("color", activeBar);
    const session = await active.locator('[data-part="session"]').boundingBox();
    const labelBox = await label.boundingBox();
    expect(labelBox!.x).toBeGreaterThanOrEqual(session!.x + session!.width);
    expect(labelBox!.y).toBeLessThan(session!.y + session!.height);
    expect(session!.y).toBeLessThan(labelBox!.y + labelBox!.height);
    await expect(active.locator('[data-part="session"]')).toHaveCSS("font-weight", "700");
    await expect(label).toHaveCSS("border-top-width", "1px");
    await expect(label).toHaveCSS("border-top-style", "solid");
    await expect(label).toHaveCSS("border-top-color", activeBar);
    const count = active.locator('[data-part="count"]');
    await expect(count).toHaveCSS("color", muted);
    const countBox = await count.boundingBox();
    const activeBox = await active.boundingBox();
    expect(countBox!.x).toBeGreaterThan(session!.x + session!.width);
    expect(countBox!.x + countBox!.width).toBeGreaterThanOrEqual(
      activeBox!.x + activeBox!.width - 2,
    );
  });

  await piece(page, "the send button", async ({ sendGround, sendInk, muted, rule }) => {
    const withAnswers = figure(page, "with answers").locator("button");
    await expect(withAnswers).toHaveCSS("background-color", sendGround);
    await expect(withAnswers).toHaveCSS("color", sendInk);

    const nothing = figure(page, "nothing answered").locator("button");
    await expect(nothing).toBeDisabled();
    await expect(nothing).toHaveCSS("color", muted);
    await expect(nothing).toHaveCSS("border-top-color", rule);
    await expect(nothing).toHaveCSS("background-color", none);
  });

  await piece(page, "the board", async ({ boardGround, ink }) => {
    await page.setViewportSize({ width: 1600, height: 900 });
    await expect(page.locator("body")).toHaveCSS("background-color", boardGround);
    const boards = figure(page, "two projects").locator('[data-piece="board"]');
    await expect(boards).toHaveCount(2);
    await expect(boards.first().locator('[data-part="project"]')).toHaveCSS("color", ink);
    const row = [await boards.nth(0).boundingBox(), await boards.nth(1).boundingBox()];
    expect(row[1]!.y, "the two projects' boards should share a top").toBe(row[0]!.y);
    expect(row[1]!.x, "the second board should be right of the first").toBeGreaterThanOrEqual(
      row[0]!.x + row[0]!.width,
    );
    const stacks = figure(page, "default").locator('[data-piece="stack"]');
    await expect(stacks).toHaveCount(2);
    const column = [await stacks.nth(0).boundingBox(), await stacks.nth(1).boundingBox()];
    expect(column[1]!.x, "the Board sample's stacks should share a left edge").toBe(column[0]!.x);
    expect(column[1]!.y, "the second stack should be below the first").toBeGreaterThanOrEqual(
      column[0]!.y + column[0]!.height,
    );
  });

  await piece(page, "the report button", async ({ cardGround, rule, ink }) => {
    const button = figure(page, "Report button").locator(
      '[data-piece="report-button"][data-state="default"]',
    );
    await expect(button).toHaveCSS("background-color", cardGround);
    await expect(button).toHaveCSS("opacity", "1");
    await expect(button).toHaveCSS("border-top-width", "1px");
    await expect(button).toHaveCSS("border-top-style", "solid");
    await expect(button).toHaveCSS("border-top-color", rule);
    await expect(button).toHaveCSS("color", ink);
    await expect(button).toHaveCSS("position", "static");
  });

  await piece(page, "the report box", async ({ cardGround, fieldGround, rule, ink, muted, errorInk }) => {
    for (const name of ["empty", "with text", "not filed"]) {
      // The "not filed" sample is named for what it lists, not for the box's state.
      const state = name === "not filed" ? "" : `[data-state="${name}"]`;
      const box = figure(page, name).locator(`[data-piece="report-box"]${state}`);
      await expect(box).toHaveCSS("background-color", cardGround);
      await expect(box).toHaveCSS("border-top-width", "1px");
      await expect(box).toHaveCSS("border-top-style", "solid");
      await expect(box).toHaveCSS("border-top-color", rule);
      await expect(box).toHaveCSS("color", ink);
      await expect(box).toHaveCSS("position", "static");
      await expect(box.locator('textarea[data-part="text"]')).toHaveCSS("background-color", fieldGround);

      const dropzone = box.locator('[data-part="dropzone"]');
      await expect(dropzone, `drop area in ${name}`).toHaveCount(1);
      await expect(dropzone).toHaveCSS("border-top-width", "1px");
      await expect(dropzone).toHaveCSS("border-top-style", "dashed");
      await expect(dropzone).toHaveCSS("border-top-color", rule);
      await expect(dropzone).toHaveCSS("color", muted);

      for (const [part, label, weight] of [
        ["file", "File", "700"],
        ["cancel", "Cancel", "400"],
      ]) {
        const action = box.locator(`[data-part="${part}"]`);
        await expect(action, `${label} in ${name}`).toHaveText(label);
        await expect(action).toHaveCSS("background-color", none);
        await expect(action).toHaveCSS("border-top-width", "1px");
        await expect(action).toHaveCSS("border-top-style", "solid");
        await expect(action).toHaveCSS("border-top-color", ink);
        await expect(action).toHaveCSS("color", ink);
        await expect(action).toHaveCSS("font-size", "14px");
        await expect(action).toHaveCSS("min-height", "32px");
        await expect(action).toHaveCSS("padding", "4px 10px");
        await expect(action).toHaveCSS("font-weight", weight);
      }
    }

    const unsent = figure(page, "not filed").locator('[data-piece="unsent-reports"]');
    await expect(unsent).toHaveCSS("position", "static");
    const refused = unsent
      .locator('[data-part="report"]')
      .filter({ has: page.locator('[data-part="discard"]') })
      .locator('[data-part="state"]');
    await expect(refused).toContainText("Not filed: ");
    await expect(refused).toHaveCSS("color", errorInk);
  });

  await piece(page, "the notice", async ({ muted }) => {
    const notice = figure(page, "Filed r1").locator('[data-piece="notice"][data-state="default"]');
    await expect(notice).toHaveText("Filed r1");
    await expect(notice).toHaveCSS("color", muted);
    await expect(notice).toHaveCSS("position", "static");
  });

  await piece(page, "the connection line", async ({ ink }) => {
    const line = figure(page, "no connection").locator('[data-piece="sync"]');
    await expect(line).toHaveCSS("position", "static");
    const reload = line.getByRole("button", { name: "Reload", exact: true });
    await expect(reload).toHaveCSS("background-color", none);
    await expect(reload).toHaveCSS("border-top-color", ink);
    await expect(reload).toHaveCSS("font-weight", "700");
  });

  await piece(page, "the keycap", async ({ ink }) => {
    const keycap = figure(page, "keycap").locator('[data-piece="keycap"]');
    await expect(keycap).toHaveText("a");
    await expect(keycap).toHaveCSS("display", "inline-block");
    await expect(keycap).toHaveCSS("border-top-width", "1px");
    await expect(keycap).toHaveCSS("border-top-style", "solid");
    await expect(keycap).toHaveCSS("border-top-color", ink);
    await expect(keycap).toHaveCSS("color", ink);
  });

  await piece(page, "the unit standings", async ({ ink, muted, pickedGround, pickedInk }) => {
    const unit = (state: string) =>
      figure(page, "tree").locator(`[data-piece="unit"][data-state="${state}"]`).first();
    const line = (state: string) => unit(state).locator('[data-part="line"]');

    for (const state of ["blocked on you", "ready to land"]) {
      await expect(line(state)).toBeVisible();
      await expect(line(state)).toHaveCSS("background-color", pickedGround);
      await expect(line(state)).toHaveCSS("color", pickedInk);
      await expect(line(state)).toHaveCSS("font-weight", "700");
    }
    for (const state of ["stopped", "landed"]) {
      await expect(line(state)).toBeVisible();
      await expect(line(state)).toHaveCSS("color", muted);
      await expect(line(state)).toHaveCSS("background-color", none);
      await expect(line(state).locator('[data-part="title"]')).toHaveCSS("color", muted);
    }
    await expect(line("working")).toBeVisible();
    await expect(line("working")).toHaveCSS("color", ink);
    await expect(line("working")).toHaveCSS("background-color", none);

    await expect(line("ready to land")).toHaveAttribute("aria-expanded", "true");
    await expect(unit("ready to land").locator('[data-part="details"]')).toBeVisible();
  });

  await piece(page, "the bead title box", async ({ cardGround, rule, ink }) => {
    for (const [caption, state, text] of [
      ["bead title", "title", "Ship the cart"],
      ["bead title error", "error", "sh-99 was not found in /work/shop"],
    ]) {
      const box = figure(page, caption).locator(`[data-piece="bead-title"][data-state="${state}"]`);
      await expect(box).toHaveText(text);
      await expect(box).toHaveCSS("background-color", cardGround);
      await expect(box).toHaveCSS("border-top-width", "1px");
      await expect(box).toHaveCSS("border-top-style", "solid");
      await expect(box).toHaveCSS("border-top-color", rule);
      await expect(box).toHaveCSS("color", ink);
      await expect(box).toHaveCSS("position", "static");
    }
  });
});

test("the report button is opaque and the same on the board and in the guide", async ({
  page,
}) => {
  for (const { scheme, background, rule, ink } of [
    {
      scheme: "light",
      background: "rgb(246, 246, 244)",
      rule: "rgb(216, 216, 212)",
      ink: "rgb(17, 17, 17)",
    },
    {
      scheme: "dark",
      background: "rgb(63, 63, 63)",
      rule: "rgb(95, 95, 95)",
      ink: "rgb(220, 220, 204)",
    },
  ] as const) {
    await page.emulateMedia({ colorScheme: scheme });

    await page.goto(`${server.url}/`);
    const board = page.locator("#report-button");
    await expect(board).toHaveCSS("background-color", background);
    await expect(board).toHaveCSS("opacity", "1");
    await expect(board).toHaveCSS("border-top-width", "1px");
    await expect(board).toHaveCSS("border-top-style", "solid");
    await expect(board).toHaveCSS("border-top-color", rule);
    await expect(board).toHaveCSS("color", ink);
    await expect(board).toHaveCSS("position", "fixed");
    await expect(board).toHaveCSS("top", "8px");
    await expect(board).toHaveCSS("right", "8px");

    await page.goto(`${server.url}/_internal/style-guide/`);
    const sample = page
      .locator("figure")
      .filter({ has: page.locator("figcaption", { hasText: /^Report button$/ }) })
      .locator('[data-piece="report-button"][data-state="default"]');
    await expect(sample).toHaveCSS("background-color", background);
    await expect(sample).toHaveCSS("opacity", "1");
  }

  await test.step("the reporter's pieces sit at their fixed places on the board", async () => {
    await page.goto(`${server.url}/`);
    const button = page.locator("#report-button");
    await expect(button).toHaveCSS("position", "fixed");
    await expect(button).toHaveCSS("top", "8px");
    await expect(button).toHaveCSS("right", "8px");

    await button.click();

    const box = page.locator("#report-box");
    await expect(box).toHaveCSS("position", "fixed");
    await expect(box).toHaveCSS("top", "72px");
    await expect(box).toHaveCSS("right", "8px");
    await expect(box).toHaveCSS("width", "320px");
  });

  await test.step("the keys hint and the report button do not overlap", async () => {
    for (const width of [1280, 390]) {
      await test.step(`${width} wide`, async () => {
        await page.setViewportSize({ width, height: 720 });
        await page.goto(`${server.url}/`);
        const hint = page.locator('[data-part="keys-hint"]');
        const button = page.locator("#report-button");
        await expect(hint).toBeVisible();
        await expect(button).toBeVisible();

        const a = (await hint.boundingBox())!;
        const b = (await button.boundingBox())!;
        const overlaps =
          a.x < b.x + b.width &&
          b.x < a.x + a.width &&
          a.y < b.y + b.height &&
          b.y < a.y + a.height;

        expect(overlaps, `hint ${JSON.stringify(a)} overlaps button ${JSON.stringify(b)}`).toBe(false);
      });
    }
  });
});
