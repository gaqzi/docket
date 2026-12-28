// A project with its beads, on a stand-in for bd that lists, shows, readies and
// sets a priority, and the wait until docket knows the project.

import { expect, APIRequestContext } from "@playwright/test";
import { chmodSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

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
