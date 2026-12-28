// Board F, the full board of the owner's size that e2e/threads/answer-field.spec.ts and
// e2e/reports/filing.spec.ts time and restart under.

import { expect, APIRequestContext } from "@playwright/test";

// Board F, built through the API: 14 sessions of 26 cards each, 364 cards.
// Every session sends 13 answered cards and withdraws 12; sessions 0 to 11
// keep one card open, so 352 cards are sent or withdrawn and 12 are shown
// (sessions 12 and 13 withdraw their 26th card too). Each shown card carries
// 6000 characters of text: 2000 in its source's briefing, 2000 in its why and
// 2000 in one detail's body, each made of repeated bead ids and file:line
// references, since splitting them into links is the work being timed. Every
// other card carries 1000 characters of plain why, so that the whole board,
// sent cards included, is about 2.4 MB of JSON, as the owner's was (dk-5lb.79).
const linkRich = (n: number) => "see dk-5lb.65 and web/src/Main.elm:12, then dk-5lb.71 in e2e/server.ts:40. ".repeat(40).slice(0, n);
const perSession = 26;

export async function buildBoardF(request: APIRequestContext, base: string, project: string): Promise<string> {
  const call = async (path: string, data: unknown) => {
    const r = await request.post(`${base}${path}`, { headers: { "Docket-Page": "builder" }, data });
    expect(r.status(), `POST ${path} should succeed`).toBe(200);
  };
  const shownIds: string[] = [];
  for (let s = 0; s < 14; s++) {
    const asks = Array.from({ length: perSession }, (_, i) => {
      const shown = s < 12 && i === perSession - 1;
      return {
        question: `Which port for service ${s}-${i}?`,
        options: ["8080", "9090"],
        recommendation: "8080",
        why: shown ? linkRich(2000) : "It is the simplest. ".repeat(50),
        details: shown ? [{ title: "Why 8080", body: linkRich(2000) }] : [],
      };
    });
    await call("/api/asks", { session: `f${s}`, project, source: `story-${s}`, kind: "story", briefing: linkRich(2000), asks });
    if (s < 12) shownIds.push(`c${s * perSession + perSession}`);
  }
  await Promise.all(
    Array.from({ length: 14 }, async (_, s) => {
      const first = s * perSession + 1;
      const sent = Array.from({ length: 13 }, (_, i) => first + i);
      const withdrawn = Array.from({ length: s < 12 ? 12 : 13 }, (_, i) => first + 13 + i);
      await Promise.all(sent.map((n) => call(`/api/cards/c${n}/answer`, { answer: "8080" })));
      await call(`/api/sessions/f${s}/send`, {});
      await call(`/api/sessions/f${s}/withdraw`, { cards: withdrawn.map((n) => `c${n}`) });
    }),
  );
  return shownIds[0];
}
