// The backlog of a docket, for the specs that need its project known.

import { expect, APIRequestContext } from "@playwright/test";

// Resolves once GET /api/backlog of the server at url lists alpha and no other
// project: a project is known once its prefix is looked up, which runs in the
// background.
export async function alphaListed(request: APIRequestContext, url: string) {
  await expect
    .poll(
      async () => {
        const reply = await request.get(`${url}/api/backlog`);
        if (!reply.ok()) return `status ${reply.status()}`;
        const body: { projects: { name: string }[] } = await reply.json();
        return body.projects.map((project) => project.name);
      },
      { message: "GET /api/backlog should list alpha" },
    )
    .toEqual(["alpha"]);
}
