// That the style guide draws its components from the palette, dark and light,
// each start form keeps its own choices, and Start and Close do not reload it.
// The cases: the Elm and Go tests of page.

import { test, expect, Page } from "@playwright/test";
import { Server, startServer } from "../helpers/docket";

let server: Server;

test.beforeAll(async () => {
  server = await startServer();
});

test.afterAll(() => {
  server?.stop();
});

// The colours as the browser computes them; the palette's variables and their
// values are pinned in internal/server/styleguide_test.go.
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

test("the style guide draws every component from the palette", async ({ page }) => {
  await page.goto(`${server.url}/_internal/style-guide/`);

  await piece(page, "the parked thread", async ({ muted }) => {
    const parked = figure(page, "parked").locator('[data-piece="card"][data-state="parked"]');
    await expect(parked).toBeVisible();
    await expect(parked.locator('[data-part="tag"]')).toHaveText("parked");
    await expect(parked.locator('[data-part="question"]')).toHaveCSS("color", muted);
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

  await piece(page, "the projects", async ({ boardGround, ink }) => {
    await page.setViewportSize({ width: 1600, height: 900 });
    await expect(page.locator("body")).toHaveCSS("background-color", boardGround);
    const projects = figure(page, "two projects").locator('[data-piece="board"]');
    await expect(projects).toHaveCount(2);
    await expect(projects.first().locator('[data-part="project"]')).toHaveCSS("color", ink);
    const row = [await projects.nth(0).boundingBox(), await projects.nth(1).boundingBox()];
    expect(row[1]!.y, "the two projects should share a top").toBe(row[0]!.y);
    expect(row[1]!.x, "the second project should be right of the first").toBeGreaterThanOrEqual(
      row[0]!.x + row[0]!.width,
    );
    const stacks = figure(page, "default").locator('[data-piece="stack"]');
    await expect(stacks).toHaveCount(2);
    const column = [await stacks.nth(0).boundingBox(), await stacks.nth(1).boundingBox()];
    expect(column[1]!.x, "the Board sample's stacks should share a left edge").toBe(column[0]!.x);
    expect(column[1]!.y, "the second stack should be below the first").toBeGreaterThanOrEqual(
      column[0]!.y + column[0]!.height,
    );
    const caption = await figure(page, "default").locator("figcaption").boundingBox();
    const next = await figure(page, "removed").boundingBox();
    expect(
      next!.y - (caption!.y + caption!.height),
      "the removed Board sample should start a row gap under the default sample's caption",
    ).toBeGreaterThanOrEqual(24);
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

  await piece(page, "the reports list", async ({ cardGround, rule }) => {
    const list = figure(page, "reports list").locator('[data-piece="reports-list"]');
    await expect(list).toHaveCSS("position", "static");
    await expect(list).toHaveCSS("background-color", cardGround);
    await expect(list).toHaveCSS("border-top-width", "1px");
    await expect(list).toHaveCSS("border-top-style", "solid");
    await expect(list).toHaveCSS("border-top-color", rule);
  });

  await piece(page, "the start form", async ({ cardGround, rule }) => {
    const form = figure(page, "start form").locator('[data-piece="start-box"]');
    await expect(form).toHaveCSS("position", "static");
    await expect(form).toHaveCSS("background-color", cardGround);
    await expect(form).toHaveCSS("border-top-width", "1px");
    await expect(form).toHaveCSS("border-top-style", "solid");
    await expect(form).toHaveCSS("border-top-color", rule);
  });

  await test.step("each start form keeps its own choices", async () => {
    // This step alone proves it: of the radio buttons that share a name only
    // one stays checked, unless each set has a form of its own.
    const forms = page.locator('[data-piece="start-box"]');
    await expect(forms).toHaveCount(10);
    for (const form of await forms.all()) {
      await expect(form.locator('input[name="start-mode"]:checked')).toHaveCount(1);
    }

    const offering = forms.filter({ has: page.locator('input[name="start-project"]') });
    await expect(offering).toHaveCount(7);
    for (const form of await offering.all()) {
      await expect(form.locator('input[name="start-project"]:checked')).toHaveCount(1);
    }
  });

  await test.step("Start and Close do not load the page anew", async () => {
    // This step alone proves it. Heard on the window, after the form's own
    // listener has had its say. The list is lost if the page loads again.
    await page.evaluate(() => {
      const kept = window as unknown as { submitsStopped: boolean[] };
      kept.submitsStopped = [];
      window.addEventListener("submit", (event) => kept.submitsStopped.push(event.defaultPrevented));
    });
    const form = figure(page, "start form");

    await form.getByRole("button", { name: "Start", exact: true }).click();
    await form.getByRole("button", { name: "Close", exact: true }).click();

    const stopped = await page.evaluate(
      () => (window as unknown as { submitsStopped?: boolean[] }).submitsStopped,
    );
    expect(stopped).toEqual([true, true]);
  });

  await piece(page, "the start button for ticked beads", async ({ cardGround, rule }) => {
    const bar = figure(page, "selected").locator(".selection-bar");
    await expect(bar).toHaveCSS("position", "static");
    const button = bar.locator("button");
    await expect(button).toHaveCSS("background-color", cardGround);
    await expect(button).toHaveCSS("border-top-width", "1px");
    await expect(button).toHaveCSS("border-top-style", "solid");
    await expect(button).toHaveCSS("border-top-color", rule);
    // The bar's own height and no more: nothing is ticked on this page.
    await expect(page.locator("html")).toHaveCSS("scroll-padding-top", "48px");
    const caption = await figure(page, "selected").locator("figcaption").boundingBox();
    const next = await figure(page, "backlog project").boundingBox();
    expect(
      next!.y - (caption!.y + caption!.height),
      "the backlog project sample should start a row gap under the selected sample's caption",
    ).toBeGreaterThanOrEqual(24);
  });

  // In the guide it stands among the samples; where it stands when you file a
  // report is e2e/reports/filing.spec.ts.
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

  await piece(page, "the feed", async ({ muted, errorInk, rule }) => {
    const entries = figure(page, "feed").locator('[data-piece="feed-entry"]');
    await expect(entries).toHaveCount(2);
    for (const entry of await entries.all()) {
      await expect(entry.locator('[data-part="about"]')).toHaveCSS("color", muted);
      await expect(entry).toHaveCSS("border-bottom-width", "1px");
      await expect(entry).toHaveCSS("border-bottom-style", "solid");
      await expect(entry).toHaveCSS("border-bottom-color", rule);
    }
    const refused = entries.nth(1).locator('[data-part="refused"]');
    await expect(refused).toHaveText("Not sent: docket is stopping");
    await expect(refused).toHaveCSS("color", errorInk);
  });

  await piece(page, "the slots field", async ({ errorInk }) => {
    const field = figure(page, "slots, not applied").locator('[data-part="slots"] input');
    await expect(field).toHaveCSS("border-top-color", errorInk);
  });

  await piece(page, "the headings", async () => {
    // A heading inside a sample is the page's own, bold as the page has it.
    const headings = figure(page, "backlog project").locator('h3[data-part="heading"]');
    await expect(headings).toHaveCount(5);
    for (const heading of await headings.all()) {
      await expect(heading).toHaveCSS("font-weight", "700");
    }

    const titles = page.locator(".guide > h3");
    await expect(titles.filter({ hasText: /^Backlog$/ })).toHaveCount(1);
    for (const title of await titles.all()) {
      await expect(title).toHaveCSS("font-size", "15px");
      await expect(title).toHaveCSS("font-weight", "500");
    }
  });
});
