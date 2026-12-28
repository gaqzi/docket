// That the Backlog lists what bd has in a project, that you fold the project and
// find its beads by label, and that you go from a bead to its session in Work.
// The cases: the Elm and Go tests of backlog.

import { test, expect } from "@playwright/test";
import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fontBead, loginBead, projectKnown, startWithProject } from "../helpers/project";
import { barBottom, currentSection, frames, restingY, sectionLink } from "../helpers/screen";
import {
  lineOf, loseLineById, projectHeader, projectInWork, sessionLine, sessionRow, whileFolded, whileUnfolded,
} from "../work/you";
import {
  focusedBeads, listedBeads, listedIds, listedTitle, openBacklog, projectLine, projectNames, projectShown,
} from "./you";

test.describe("backlog", () => {
  let docket: Awaited<ReturnType<typeof startWithProject>>;

  test.beforeAll(async () => {
    // Listed against priority order, so the page's order is not bd's.
    docket = await startWithProject([fontBead, loginBead]);
  });

  test.afterAll(() => {
    docket?.stop();
  });

  test("an unclosed bead is listed with its status and priority", async ({
    page,
    request,
  }) => {
    await openBacklog(page, request, docket.server.url);
    await expect(projectNames(page)).toHaveText(["alpha"]);
    await expect
      .poll(() => listedBeads(page))
      .toEqual([
        { id: "al-1", title: "Fix the login", status: "open", priority: "P1" },
        {
          id: "al-2",
          title: "Pick a font",
          status: "in_progress",
          priority: "P2",
        },
      ]);
  });

  test("you fold a project, and unfold it", async ({
    page,
    request,
  }) => {
    await openBacklog(page, request, docket.server.url);
    const unfolded = {
      expanded: "true",
      mark: "▾",
      name: "alpha",
      count: "2 beads",
      beads: ["al-1", "al-2"],
    };
    await expect.poll(() => projectShown(page)).toEqual(unfolded);

    await projectLine(page).click();

    await expect
      .poll(() => projectShown(page))
      .toEqual({ ...unfolded, expanded: "false", mark: "▸", beads: [] });

    await projectLine(page).click();

    await expect.poll(() => projectShown(page)).toEqual(unfolded);
  });
});

test.describe("a search of the backlog", () => {
  let docket: Awaited<ReturnType<typeof startWithProject>>;

  // al-2 and al-3 are al-1's children. al-2's label with a j keeps it listed
  // once a j is typed after "triage".
  test.beforeAll(async () => {
    docket = await startWithProject([
      { ...loginBead, issue_type: "epic", labels: ["area:cart"] },
      { ...fontBead, parent: "al-1", labels: ["area:jobs", "triage"] },
      { ...loginBead, id: "al-3", parent: "al-1", labels: ["area:mail"] },
    ]);
  });

  test.afterAll(() => {
    docket?.stop();
  });

  test("you find beads by label", async ({
    page,
    request,
  }) => {
    await openBacklog(page, request, docket.server.url);
    const field = page.getByLabel("Find by label");
    await expect(listedIds(page)).toHaveText(["al-1", "al-3", "al-2"]);

    await expect(field).toBeVisible();
    await field.pressSequentially("triage");

    await expect(listedIds(page)).toHaveText(["al-1", "al-2"]);

    await test.step("you see a bead muted when only a bead under it matches", async () => {
      await expect(listedTitle(page, "Fix the login"), "al-1, above the match").toHaveCSS(
        "color",
        "rgb(107, 107, 102)",
      );
      await expect(listedTitle(page, "Pick a font"), "al-2, the match").toHaveCSS(
        "color",
        "rgb(17, 17, 17)",
      );
    });

    await test.step("you type j in the field, and no focus moves", async () => {
      await field.pressSequentially(" j");

      await expect(field).toHaveValue("triage j");
      await expect(listedIds(page)).toHaveText(["al-1", "al-2"]);
      // The page draws on the next frame, after any move the key made.
      await frames(page, 2);
      await expect(focusedBeads(page)).toHaveCount(0);
    });
  });
});

test.describe("the session on a bead's line", () => {
  let docket: Awaited<ReturnType<typeof startWithProject>>;

  // al-1 is in progress in the running session "Cart dispatch", whose record
  // of it is in alpha. The records of abacus and zeta, whose names sort before
  // and after alpha's, put 40 lines above the session's line in Work and
  // 40 below, so that it can be scrolled to any place in the window.
  const session = "s-1a2b3c4d5e";

  test.beforeAll(async () => {
    docket = await startWithProject([{ ...loginBead, status: "in_progress" }]);
    writeFileSync(
      join(docket.server.sessions, `${process.pid}.json`),
      JSON.stringify({
        pid: process.pid,
        sessionId: session,
        name: "Cart dispatch",
        cwd: docket.alpha,
      }),
    );
    const records = join(docket.alpha, ".dispatch/cart/work-status");
    mkdirSync(records, { recursive: true });
    const record = (id: string, project: string, of: string) =>
      writeFileSync(
        join(records, id),
        [
          "version: 1",
          `project: ${project}`,
          "title: Cart",
          "standing: working",
          `session: ${of}`,
          `session pid: ${process.pid}`,
          "",
        ].join("\n"),
      );
    record("al-1", docket.alpha, session);
    for (let n = 1; n <= 40; n++) {
      record(`ab-${n}`, "/p/abacus", "s-abacus");
      record(`ze-${n}`, "/p/zeta", "s-zeta");
    }
  });

  test.afterAll(() => {
    docket?.stop();
  });

  test("you go from a bead to its session's line in Work", async ({
    page,
    request,
  }) => {
    await projectKnown(request, docket.server.url, "alpha");
    await page.goto(`${docket.server.url}/work`);
    const alpha = projectInWork(page, "alpha");
    const inAlpha = sessionLine(alpha, "Cart dispatch");
    await expect(inAlpha).toBeVisible();
    await expect(
      inAlpha,
      "the session's line should start out of view",
    ).not.toBeInViewport();
    await projectHeader(alpha).click();
    await expect(whileFolded(alpha)).toHaveCount(1);
    // Left at its top, so that only the jump to the line brings it into view.
    await page.evaluate(() => window.scrollTo(0, 0));
    await sectionLink(page, "Backlog").click();

    const named = page.getByRole("button", {
      name: "Cart dispatch, on the Work tab",
    });
    await expect(named).toHaveText("Cart dispatch");
    await named.click();

    await expect(currentSection(page)).toHaveText("Work");
    await expect(whileUnfolded(alpha)).toHaveCount(1);
    const line = lineOf(page, "alpha", session);
    await expect(line).toBeInViewport();
    // Read once the page rests, when no later scroll can still move the line.
    await restingY(page);
    const bottom = await barBottom(page);
    const place = await sessionRow(line)
      .evaluate((el, under) => {
        const box = el.getBoundingClientRect();
        return {
          underTheBar: box.top < under - 0.5,
          belowTheWindow: box.bottom > window.innerHeight + 0.5,
        };
      }, bottom);
    expect(place, "the session's line should stay in view").toEqual({
      underTheBar: false,
      belowTheWindow: false,
    });

    await test.step("the line has gone, and you see Work from its top", async () => {
      expect(
        await page.evaluate(() => window.scrollY),
        "Work should be left scrolled down",
      ).toBeGreaterThan(0);
      await sectionLink(page, "Backlog").click();
      await expect(named).toBeVisible();
      // The button and the line are drawn from one reply of docket's, so the page
      // cannot be given one without the other: the lookup of the line by its id,
      // which the jump makes, finds nothing instead.
      await loseLineById(page, "alpha", session);

      await named.click();

      await expect(currentSection(page)).toHaveText("Work");
      await expect(line).toHaveCount(1);
      // A return to where Work was left comes a frame or more after the press.
      expect(await restingY(page), "Work's scroll").toBe(0);
    });
  });
});
