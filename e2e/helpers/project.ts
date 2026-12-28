// A project with its beads, on a stand-in for bd that lists, shows, readies and
// sets a priority, what that bd was asked to set, a docket that has one such
// project, and the wait until docket knows the project.

import { expect, APIRequestContext } from "@playwright/test";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "./docket";
import { session } from "./session";

// The stand-in answers from the .fixture folder of the project it runs in, as
// writeProject writes it. No bead is ready. It records each
// `bd update --priority <n> -- <id>` in .fixture/updates and sets that priority
// in the bead as listed and as shown.
const standIn = `#!/bin/sh
case "$*" in
"config get issue_prefix") cat .fixture/prefix; exit ;;
"list --json --limit 0") cat .fixture/list.json; exit ;;
"ready --json --limit 0") echo '[]'; exit ;;
esac
not_found() {
  echo "Error: no issue found matching \\"$1\\" (not found)" >&2
  exit 1
}
if [ "$#" = 4 ] && [ "$1 $2 $3" = "show --json --" ]; then
  [ -f ".fixture/$4.json" ] || not_found "$4"
  cat ".fixture/$4.json"
  exit
fi
if [ "$#" = 5 ] && [ "$1 $2 $4" = "update --priority --" ]; then
  [ -f ".fixture/$5.json" ] || not_found "$5"
  echo "$*" >> .fixture/updates
  sed -i "/\\"id\\":\\"$5\\"/s/\\"priority\\":[0-9]/\\"priority\\":$3/" .fixture/list.json ".fixture/$5.json"
  exit
fi
echo "unexpected bd call: $*" >&2
exit 2
`;

// Writes the stand-in into dir/bin and returns the environment that makes it
// the bd of a server, for startServer.
export function bdStandIn(dir: string): { PATH: string } {
  const bin = join(dir, "bin");
  mkdirSync(bin, { recursive: true });
  writeFileSync(join(bin, "bd"), standIn);
  chmodSync(join(bin, "bd"), 0o755);
  return { PATH: `${bin}:${process.env.PATH}` };
}

export type Bead = { id: string; [field: string]: unknown };

// Makes the folder project a project of the stand-in, with that issue prefix
// and those unclosed beads.
export function writeProject(project: string, prefix: string, beads: Bead[]) {
  const fixture = join(project, ".fixture");
  mkdirSync(fixture, { recursive: true });
  writeFileSync(join(fixture, "prefix"), `${prefix}\n`);
  // One bead to a line, so that a priority is set in its own bead only.
  const lines = beads.map((bead) => JSON.stringify(bead));
  writeFileSync(join(fixture, "list.json"), `[${lines.join(",\n")}]\n`);
  beads.forEach((bead, i) => writeFileSync(join(fixture, `${bead.id}.json`), `[${lines[i]}]\n`));
}

// The calls of the stand-in that set a priority in the project, the oldest
// first; none while there was none.
export function priorityUpdates(project: string): string[] {
  const updates = join(project, ".fixture", "updates");
  return existsSync(updates) ? readFileSync(updates, "utf8").trim().split("\n") : [];
}

// Two beads for a project of the prefix al.
export const loginBead = { id: "al-1", title: "Fix the login", status: "open", priority: 1, issue_type: "task" };
export const fontBead = { id: "al-2", title: "Pick a font", status: "in_progress", priority: 2, issue_type: "task" };

// Starts a docket that knows the project alpha, at the folder alpha, by an ask
// of the session s1. Its bd is the stand-in, with the prefix al and those
// beads. stop ends docket and removes the project.
export async function startWithProject(beads: Bead[]): Promise<{ server: Server; alpha: string; stop: () => void }> {
  const tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
  const env = bdStandIn(tmp);
  const alpha = join(tmp, "alpha");
  writeProject(alpha, "al", beads);
  const server = await startServer([], undefined, env);
  await session(server.url, "s1", alpha).asks([{ question: "Which first?", options: ["Login", "Font"] }], {
    briefing: "the login story",
  });
  const stop = () => {
    server.stop();
    rmSync(tmp, { recursive: true, force: true });
  };
  return { server, alpha, stop };
}

// Resolves once GET /api/backlog of the server at url lists a project of that
// name, among any others: a project is known once its prefix is looked up,
// which runs in the background.
export async function projectKnown(request: APIRequestContext, url: string, name: string) {
  await expect
    .poll(
      async () => {
        const reply = await request.get(`${url}/api/backlog`);
        if (!reply.ok()) return `status ${reply.status()}`;
        const body: { projects: { name: string }[] } = await reply.json();
        return body.projects.map((project) => project.name);
      },
      { message: `GET /api/backlog should list ${name}` },
    )
    .toContain(name);
}
