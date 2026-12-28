// What you see and do on the threads. This is the one place that knows their
// markup.

import type { Locator, Page } from "@playwright/test";

// A thread, by its question.
export const thread = (page: Page, question: string) =>
  page.locator('[data-piece="card"]', { has: page.locator('[data-part="question"]', { hasText: question }) });

// The stack of a session, by the session's id.
export const stack = (page: Page, session: string) => page.locator(`#stack-${session}`);

// How many of a stack's threads are answered, such as "1/4", and the word
// beside it.
export const countFigure = (stack: Locator) => stack.locator('[data-part="count"] [data-part="figure"]');
export const countLabel = (stack: Locator) => stack.locator('[data-part="count"] [data-part="label"]');

// What the asks of one source stand under, by the source's name, and in it the
// briefing and the briefing's first line.
export const source = (page: Page, name: string) => page.locator('[data-part="source"]', { hasText: name });
export const briefing = (source: Locator) => source.locator('[data-part="briefing"]');
export const sourceLine = (source: Locator) => source.locator('[data-part="source-line"]');

// The button of one option, by all it reads.
export const option = (thread: Locator, label: string) => thread.getByRole("button", { name: label, exact: true });

export const pick = (thread: Locator, label: string) => option(thread, label).click();

// Types into a thread's field, which keeps the focus.
export const type = (thread: Locator, text: string) => thread.getByRole("textbox").fill(text);

export const use = (thread: Locator) => thread.getByRole("button", { name: "Use", exact: true }).click();

export const park = (thread: Locator) => thread.getByRole("button", { name: "park", exact: true }).click();

// Presses the button that sends that many answers.
export const send = (page: Page, answers: number) =>
  page.getByRole("button", { name: answers === 1 ? "Send 1 answer" : `Send ${answers} answers` }).click();

// A thread only while it is open.
export const whileOpen = (thread: Locator) => thread.and(thread.page().locator('[data-state="open"]'));

// What an answered thread shows, and the typed answer on it.
export const answeredLabel = (thread: Locator) => thread.locator(".answered-label");
export const typedAnswer = (thread: Locator) => thread.locator(".chip-typed");

export const parkedTag = (thread: Locator) => thread.locator('[data-part="tag"]', { hasText: "parked" });

// A thread only while it, or something in it, has the browser's focus.
export const withFocus = (thread: Locator) => thread.and(thread.page().locator(":focus-within"));
