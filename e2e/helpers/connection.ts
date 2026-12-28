// The way between the page and docket, gone wrong: a reply lost, a request
// held, docket out of reach and back again. path is the address the act takes,
// as Playwright's route reads it.

import type { Page, Route } from "@playwright/test";

type Path = string | RegExp;

// Docket takes the next request to path, and the page never hears its reply.
// Later requests pass. Returns a wait until that reply is lost.
export async function loseReply(page: Page, path: Path): Promise<() => Promise<void>> {
  let done = () => {};
  const lost = new Promise<void>((resolve) => (done = resolve));
  await page.context().route(
    path,
    async (route) => {
      await route.fetch();
      await route.abort();
      done();
    },
    { times: 1 },
  );
  return () => lost;
}

// Holds the next request to path before docket has it. Later requests pass.
// Returns what waits for the held request and lets it through.
export async function holdRequest(page: Page, path: Path): Promise<() => Promise<void>> {
  let arrived: (route: Route) => void = () => {};
  const held = new Promise<Route>((resolve) => (arrived = resolve));
  await page.context().route(path, (route) => arrived(route), { times: 1 });
  return async () => (await held).continue();
}

// Fails every request to path, by default all of docket's API, before docket
// has it. Returns what brings docket back.
export async function outOfReach(page: Page, path: Path = "**/api/**"): Promise<() => Promise<void>> {
  const fail = (route: Route) => route.abort();
  await page.context().route(path, fail);
  return () => page.context().unroute(path, fail);
}
