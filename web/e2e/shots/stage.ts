// SPDX-License-Identifier: AGPL-3.0-only

// What a screenshot needs of the demo server beyond the seed's scenario (src/seed/seed.ts), through the client and
// admin APIs: the scenario's people signed in, and the server's job queue at rest, so that each run shows the same.

import type { Api } from "@mycroblog/mykit";
import { personOf } from "../src/scenario";
import { signIn } from "../src/seed/sign-in";

function body<T>(data: T | undefined, what: string): T {
  if (data === undefined) throw new Error(`shots: ${what} was refused`);
  return data;
}

/** Signs the scenario's people in through the API, each once, from an address of the shots' own. */
export class Stage {
  readonly #server: string;
  readonly #apis = new Map<string, Promise<Api>>();

  /** The demo server at `server`. */
  constructor(server: string) {
    this.#server = server;
  }

  api(username: string): Promise<Api> {
    let api = this.#apis.get(username);
    if (api === undefined) {
      api = signIn(this.#server, personOf(username), undefined, undefined, "198.18.255.1");
      this.#apis.set(username, api);
    }
    return api;
  }

  /**
   * Waits until the server's job queue holds no job that is due: the notifications, the counts and the timelines that
   * the jobs make after a write are all there, so that a screen shows the same on every run.
   */
  async settled(): Promise<void> {
    const admin = await this.api("hana");
    let quiet = 0;
    for (let attempt = 0; attempt < 300 && quiet < 3; attempt++) {
      // The pending jobs come the earliest first: the first one is due, or none is.
      const { data } = await admin.GET("/admin/jobs", { params: { query: { limit: 1 } } });
      const [next] = body(data, "the job queue").items;
      const due = next !== undefined && (next.run_at === undefined || Date.parse(next.run_at) <= Date.now());
      quiet = due ? 0 : quiet + 1;
      await new Promise((resolve) => setTimeout(resolve, 200));
    }
    if (quiet < 3) throw new Error("shots: the job queue never went quiet");
  }
}
