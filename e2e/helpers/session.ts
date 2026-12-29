// What a session does, posted to docket at the addresses and with the bodies
// the mod uses. A post that docket refuses throws. Also the file Claude Code
// keeps while a session runs.

import { writeFileSync } from "node:fs";
import { join } from "node:path";

// One ask. options, recommendation and why stand in for a test that reads none
// of them.
export type Ask = {
  question: string;
  options?: string[];
  recommendation?: string;
  why?: string;
  details?: { title: string; body: string; option?: string }[];
  follows?: string;
};

// What a session says of itself along with its state.
export type Said = { lastMessage?: string; lastPrompt?: string };

// What docket gives a session: a batch of answers or a message, with its text,
// or a rename, with its name.
export type Waiting = { kind?: "message" | "rename"; batch?: string; text?: string; name?: string; change?: string };

// Writes the file that says a session runs, into the sessions folder docket
// reads. Each session needs a live pid of its own.
export function writeSessionFile(
  sessions: string,
  file: { pid: number; sessionId: string; name: string; cwd: string; status?: string },
) {
  writeFileSync(join(sessions, `${file.pid}.json`), JSON.stringify(file));
}

// The session id, whose project is the folder project, on the docket at url.
export function session(url: string, id: string, project: string) {
  const own = `api/sessions/${encodeURIComponent(id)}`;

  const send = (path: string, body?: object, change?: string) =>
    fetch(`${url}/${path}`, {
      method: "POST",
      headers: { "Content-Type": "application/json", ...(change !== undefined && { "Docket-Change": change }) },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  const refused = (path: string, status: number, reply: string) =>
    new Error(`docket refused POST ${url}/${path}: ${status} ${reply}`);
  const post = async (path: string, body?: object, change?: string) => {
    const reply = await send(path, body, change);
    const text = await reply.text();
    if (!reply.ok) throw refused(path, reply.status, text);
    return text;
  };
  const says = async (state: { status: string; waitingFor?: string }, said: Said) => {
    await post(`${own}/state`, { ...state, ...said, project });
  };

  return {
    // Says that it runs in the Rex tab docket started under that name.
    async reportsIn(tab: string) {
      await post(`${own}/started`, { tab });
    },

    // Puts asks on the docket, and returns their thread ids in their order.
    async asks(asks: Ask[], from: { source?: string; topic?: string; briefing?: string; kind?: string } = {}): Promise<string[]> {
      const body = {
        session: id,
        project,
        source: "story-1",
        briefing: "the next step",
        kind: "story",
        ...from,
        asks: asks.map((ask) => {
          const options = ask.options ?? ["Yes", "No"];
          return { recommendation: options[0], why: "It is quick.", ...ask, options };
        }),
      };
      return JSON.parse(await post("api/asks", body, crypto.randomUUID())).ids;
    },

    async withdraws(...cards: string[]) {
      await post(`${own}/withdraw`, { cards }, crypto.randomUUID());
    },

    // waitingFor is what it waits for, such as "permission prompt".
    async waits(waitingFor: string, said: Said = {}) {
      await says({ status: "waiting", waitingFor }, said);
    },

    async goesIdle(said: Said = {}) {
      await says({ status: "idle" }, said);
    },

    async goesBusy(said: Said = {}) {
      await says({ status: "busy" }, said);
    },

    async ends() {
      await post(`${own}/ended`);
    },

    // Returns docket's answer, the entry's id.
    async putsOnFeed(title: string, text: string): Promise<{ id: string }> {
      return JSON.parse(await post("api/feed", { session: id, project, title, text }, crypto.randomUUID()));
    },

    // Takes what is waiting for it, or undefined when nothing is. A rename is
    // given again at each take, as this never says that it has run.
    async takes(): Promise<Waiting | undefined> {
      const path = `${own}/claim`;
      const reply = await send(path, { on: true, renames: true });
      const text = await reply.text();
      if (reply.status === 204) return undefined;
      if (!reply.ok) throw refused(path, reply.status, text);
      return JSON.parse(text);
    },
  };
}
