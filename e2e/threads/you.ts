// What you see and do on the threads. This is the one place that knows their
// markup.

import type { Locator, Page } from "@playwright/test";
import { frames } from "../helpers/screen";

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
// briefing and the briefing's first line; and the heading of the topic over it.
export const source = (page: Page, name: string) => page.locator('[data-part="source"]', { hasText: name });
export const topicHeading = (page: Page, name: string) => page.locator('[data-part="topic"]', { hasText: name });
export const briefing = (source: Locator) => source.locator('[data-part="briefing"]');
export const sourceLine = (source: Locator) => source.locator('[data-part="source-line"]');

// The button of one option, by all it reads.
export const option = (thread: Locator, label: string) => thread.getByRole("button", { name: label, exact: true });

export const pick = (thread: Locator, label: string) => option(thread, label).click();

// Types into a thread's field, which keeps the focus.
export const type = (thread: Locator, text: string) => thread.getByRole("textbox").fill(text);

export const use = (thread: Locator) => thread.getByRole("button", { name: "Use", exact: true }).click();

// The button that uses what is in a thread's field.
export const useButton = (thread: Locator) => thread.getByRole("button", { name: "Use", exact: true });

// Presses a button with the mouse and holds it until six frames are drawn, as a
// hand does; Playwright's own click can be over before the page draws again.
export async function pressAndHold(button: Locator) {
  const { x, y, width, height } = (await button.boundingBox())!;
  const page = button.page();
  await page.mouse.move(x + width / 2, y + height / 2);
  await page.mouse.down();
  await frames(page, 6);
}

export const park = (thread: Locator) => thread.getByRole("button", { name: "park", exact: true }).click();

// Presses the button that sends that many answers.
export const send = (page: Page, answers: number) =>
  page.getByRole("button", { name: answers === 1 ? "Send 1 answer" : `Send ${answers} answers` }).click();

// A thread only while it is open.
export const whileOpen = (thread: Locator) => thread.and(thread.page().locator('[data-state="open"]'));

// What an answered thread shows, and the typed answer on it.
export const answeredLabel = (thread: Locator) => thread.locator(".answered-label");
export const typedAnswer = (thread: Locator) => thread.locator(".typed-answer");

export const parkedTag = (thread: Locator) => thread.locator('[data-part="tag"]', { hasText: "parked" });

// A thread only while it, or something in it, has the browser's focus.
export const withFocus = (thread: Locator) => thread.and(thread.page().locator(":focus-within"));

// A thread only while you are on it, only while you are typing in it, and only
// while you are neither. The last leaves out the thread marked "Start here".
export const whileOn = (thread: Locator) => thread.and(thread.page().locator('[data-place="focused"]'));
export const whileTypingIn = (thread: Locator) => thread.and(thread.page().locator('[data-place="typing"]'));
export const whileElsewhere = (thread: Locator) => thread.and(thread.page().locator('[data-place="none"]'));

// A thread only while its answer is an option you picked, and only while it is
// one you typed.
export const whilePickAnswered = (thread: Locator) =>
  thread.and(thread.page().locator('[data-state="answered, picked"]'));
export const whileTypeAnswered = (thread: Locator) =>
  thread.and(thread.page().locator('[data-state="answered, typed"]'));

// What says on a thread that what you did to it is not sent yet.
export const notSentLine = (thread: Locator) => thread.locator('[data-part="unsent"]');

export const typingTag = (thread: Locator) => thread.locator('[data-part="tag"]', { hasText: "Typing" });

// The "Start here" mark, on one thread or on the whole page.
export const startHereTag = (within: Page | Locator) =>
  within.locator('[data-part="tag"]', { hasText: "Start here" });

export const firstOption = (thread: Locator) => thread.locator(".options button").first();

// What a stack says of its session: the session's name, its mark such as
// "replaced by", and the word that the stack is the one you are on.
export const sessionName = (stack: Locator) => stack.locator('[data-part="session"]');
export const sessionMark = (stack: Locator) => stack.locator('[data-part="session-mark"]');
export const activeLabel = (stack: Locator) => stack.locator('[data-part="active-label"]');

// A thread by its question, in one stack only, for a question asked twice.
export const threadIn = (stack: Locator, question: string) =>
  thread(stack.page(), question).and(stack.locator('[data-piece="card"]'));

// A thread only while it is parked.
export const whileParked = (thread: Locator) => thread.and(thread.page().locator('[data-state="parked"]'));

export const parkButton = (thread: Locator) => thread.getByRole("button", { name: "park", exact: true });

// A thread's question, where a click opens a folded thread.
export const questionLine = (thread: Locator) => thread.locator('[data-part="question"]');

// The option buttons of a thread, all its buttons, and its fields.
export const options = (thread: Locator) => thread.locator(".options button");
export const buttons = (thread: Locator) => thread.locator("button");
export const fields = (thread: Locator) => thread.locator("textarea");

// A detail of a thread, and what you click to open it.
export const detail = (thread: Locator) => thread.locator("details");
export const detailToggle = (thread: Locator) => thread.locator("summary");

// What the window shows of a part of the page, as it is and with the text of
// every detail made invisible, its room kept: the two differ when some of that
// text shows there.
export async function seenWithAndWithoutDetails(
  page: Page,
  clip: { x: number; y: number; width: number; height: number },
) {
  const shown = await page.screenshot({ clip });
  const hiding = await page.addStyleTag({ content: "details > * { visibility: hidden !important }" });
  const hidden = await page.screenshot({ clip });
  await hiding.evaluate((style) => (style as Element).remove());
  return { shown, hidden };
}

// A path to a file, named in a thread.
export const fileLink = (thread: Locator) => thread.locator('[data-part="file-link"]');

// The hints beside a thread's field, and the column its text stands in.
export const hints = (thread: Locator) => thread.locator('[data-part="hint"]');
export const textColumn = (thread: Locator) => thread.locator(":scope > div");

// A paragraph of an opened detail, by what it reads.
export const detailText = (thread: Locator, text: string) => detail(thread).locator("p", { hasText: text });

// A detail of a thread, by its title.
export const detailTitled = (thread: Locator, title: string) =>
  detail(thread).filter({ has: thread.page().locator("summary", { hasText: title }) });

// An option's details, shown apart from the options: in one thread or on the
// whole page.
export const optionDetails = (within: Page | Locator) => within.locator('[data-piece="option-details"]');

// One scroll of the page: where to, whether the thread's end was then still
// below the room kept at the window's bottom, so the page had further to go, and
// whether you were on the thread.
export type Seen = { y: number; short: boolean; on: boolean };

// Records every scroll of the page from now on, as window.seen, looking the
// thread up anew each time as the page may draw it again. Returns where the page
// starts.
export const recordScrollTo = (thread: Locator, room: number) =>
  thread.evaluate((el, room) => {
    const id = el.id;
    const seen: Seen[] = [];
    Object.assign(window, { seen });
    window.addEventListener("scroll", () => {
      const el = document.getElementById(id)!;
      seen.push({
        y: window.scrollY,
        short: el.getBoundingClientRect().bottom > window.innerHeight - room + 1,
        on: el.getAttribute("data-place") === "focused",
      });
    });
    return window.scrollY;
  }, room);

// The details of a thread that are open.
export const openDetails = (thread: Locator) => thread.locator("details[open]");

// What a follow-up quotes of the earlier thread, and in it that thread's
// briefing, question and answer.
export const quoteOf = (thread: Locator) => thread.locator('[data-part="follows"]');
export const quotedBriefing = (quote: Locator) => quote.locator('[data-part="follows-briefing"]');
export const quotedQuestion = (quote: Locator) => quote.locator('[data-part="follows-question"]');
export const quotedAnswer = (quote: Locator) => quote.locator('[data-part="follows-answer"]');

// The words drawn bold in a part of the page.
export const boldText = (within: Locator) => within.locator("strong");

// What the threads of one project stand under, by the project's folder.
export const underProject = (page: Page, project: string) =>
  page.locator('[data-piece="board"]', {
    has: page.getByRole("heading", { level: 2, name: project, exact: true }),
  });

// The stacks of one project.
export const stacksUnder = (project: Locator) => project.locator('[data-piece="stack"]');

// The stack of a session under one project, by the session's whole name.
export const stackIn = (project: Locator, session: string) =>
  project.locator('[data-piece="stack"]', {
    has: project.page().locator('[data-part="session"]', { hasText: new RegExp(`^${session}$`) }),
  });

// The flag of a waiting session in its stack, and in it what the session waits
// for, the first line of its last message, which you press, the rest of that
// message and the items of a numbered list in the rest.
export const waitingFlag = (stack: Locator) => stack.locator('[data-part="waiting"]');
export const waitingFor = (flag: Locator) => flag.locator('[data-part="waiting-for"]');
export const flagFirstLine = (flag: Locator) => flag.locator('summary [data-part="first-line"]');
export const flagRest = (flag: Locator) => flag.locator('[data-part="rest"]');
export const numberedItems = (within: Locator) => within.locator('[data-part="rich-text"] ol > li');

// The stack and what a source's asks stand under, each by a thread in it, and
// the same for what the threads of one project stand under.
export const stackWith = (thread: Locator) => thread.page().locator('[data-piece="stack"]').filter({ has: thread });
export const sourceWith = (thread: Locator) => thread.page().locator('[data-part="source"]').filter({ has: thread });
export const projectWith = (thread: Locator) => thread.page().locator('[data-piece="board"]').filter({ has: thread });

// What the threads of every project stand under, and the project's folder as
// read there or anywhere within a part of the page.
export const projects = (page: Page) => page.locator('[data-piece="board"]');
export const projectName = (within: Locator) => within.locator('[data-part="project"]');

// Whether first comes before second in the page's own order.
export const precedes = async (first: Locator, second: Locator) =>
  first.evaluate(
    (a, b) => !!(a.compareDocumentPosition(b!) & Node.DOCUMENT_POSITION_FOLLOWING),
    await second.elementHandle(),
  );

// Marks a part of the page with a number, and reads it back, so that a later
// look tells whether it is the same element.
export const mark = (part: Locator, number: number) =>
  part.evaluate((el, number) => void ((el as any).__kept = number), number);
export const markOf = (part: Locator) => part.evaluate((el) => (el as any).__kept as number | undefined);

// Marks a thread, its stack and its project with 0, 1 and 2, and reads the
// three marks back.
export const markWithAround = (thread: Locator) =>
  thread.evaluate((el) => {
    const marked = [el, el.closest('[data-piece="stack"]')!, el.closest('[data-piece="board"]')!];
    marked.forEach((element, number) => ((element as any).__kept = number));
  });
export const marksWithAround = (thread: Locator) =>
  thread.evaluate((el) =>
    [el, el.closest('[data-piece="stack"]')!, el.closest('[data-piece="board"]')!].map(
      (element) => (element as any).__kept as number | undefined,
    ),
  );

// The option that is the picked answer of a thread.
export const pickedOption = (thread: Locator) => thread.locator(".option-picked");

// The modal over the page, and in it the text you had typed.
export const modal = (page: Page) => page.getByRole("alertdialog");
export const typedText = (modal: Locator) => modal.locator('[data-part="typed"]');

// The threads you are on or typing in.
export const threadsOnOrTypedIn = (page: Page) =>
  page.locator('[data-piece="card"][data-place="focused"], [data-piece="card"][data-place="typing"]');

// The flags of all waiting sessions, a stack's label that says it has landed,
// and the lines left by removed stacks.
export const waitingFlags = (page: Page) => page.locator('[data-part="waiting"]');
export const landingLabel = (stack: Locator) => stack.locator('[data-part="landing"]');
export const removedLines = (page: Page) => page.locator('[data-part="removed"]');

// The projects as your eye meets them, row by row and left to right, by folder.
export const projectsLeftToRight = (page: Page) =>
  projects(page).evaluateAll((els) =>
    els
      .map((el) => {
        const r = el.getBoundingClientRect();
        return {
          name: el.querySelector('[data-part="project"]')!.textContent!,
          top: Math.round(r.top),
          left: r.left,
        };
      })
      .sort((a, b) => a.top - b.top || a.left - b.left)
      .map((e) => e.name),
  );

// The stacks of a project from the top down, by session.
export const stacksTopToBottom = (project: Locator) =>
  project.locator('[data-piece="stack"]').evaluateAll((els) =>
    els
      .map((el) => ({
        name: el.querySelector('[data-part="session"]')!.textContent!,
        top: el.getBoundingClientRect().top,
      }))
      .sort((a, b) => a.top - b.top)
      .map((e) => e.name),
  );

// The threads of a stack from the top down, by question.
export const threadsTopToBottom = (stack: Locator) =>
  stack.locator('[data-piece="card"]').evaluateAll((els) =>
    els
      .map((el) => ({
        question: el.querySelector('[data-part="question"]')!.textContent!,
        top: el.getBoundingClientRect().top,
      }))
      .sort((a, b) => a.top - b.top)
      .map((e) => e.question),
  );

// The sources of a stack from the top down, by name.
export const sourcesTopToBottom = (stack: Locator) =>
  stack.locator('[data-part="source"]').evaluateAll((els) =>
    els
      .map((el) => ({
        name: el.querySelector("span")!.textContent!,
        top: el.getBoundingClientRect().top,
      }))
      .sort((a, b) => a.top - b.top)
      .map((e) => e.name),
  );

// What you do from another page open on the docket at url: answer the thread of
// that id, and send the answers of a session's stack.
async function fromAnotherPage(url: string, path: string, body?: object) {
  const reply = await fetch(`${url}/${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json", "Docket-Page": "reader" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (reply.status !== 200) throw new Error(`docket refused POST ${url}/${path}: ${reply.status} ${await reply.text()}`);
}
export const answerElsewhere = (url: string, id: string, answer: string) =>
  fromAnotherPage(url, `api/threads/${id}/answer`, { answer });
export const sendElsewhere = (url: string, session: string) =>
  fromAnotherPage(url, `api/sessions/${session}/send`);

// What the asks of one source stand under in one stack, by the source's name.
export const sourceIn = (stack: Locator, name: string) => stack.locator('[data-part="source"]', { hasText: name });

// The words that a stack is the one you are on, of all stacks on the page.
export const activeLabels = (page: Page) => page.locator('[data-part="active-label"]');

// Where a stack's answers are sent from: all of it, its button, all of it only
// while it sends, and the spinner drawn then.
export const sendArea = (page: Page) => page.locator('[data-piece="send"]');
export const sendButtons = (page: Page) => sendArea(page).locator("button");
export const whileSending = (area: Locator) => area.and(area.page().locator('[data-state="sending"]'));
export const spinnerIn = (area: Locator) => area.locator(".spinner");

// What you press and type in on a thread: its options, park, field and Use.
export const controls = (thread: Locator) => thread.locator(".options button, .actions button, .actions textarea");

// The option a thread suggests, and why in one line.
export const suggestionOf = (thread: Locator) => thread.locator('[data-part="suggestion"]');

// Every thread on the page.
export const allThreads = (page: Page) => page.locator('[data-piece="card"]');
