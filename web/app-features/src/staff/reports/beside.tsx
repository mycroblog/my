// SPDX-License-Identifier: AGPL-3.0-only

// The queue beside a report's screen (queue.tsx) as the app's shell places it, which the app loads with the page: the
// queue's code comes with the report's route (screen.tsx, `fetchReportQueueBeside`), and nothing stands in its place
// until it came, as while the queue itself is read.

import { useSyncExternalStore, type ComponentProps, type ComponentType, type ReactNode } from "react";

type QueueProps = ComponentProps<typeof import("./queue").ReportQueueBeside>;

/** The queue, once its code is here, and who waits for it. */
let queue: ComponentType<QueueProps> | undefined;
const waiting = new Set<() => void>();

/** The queue's code came. */
export function placeReportQueue(came: ComponentType<QueueProps>): void {
  queue = came;
  for (const tell of [...waiting]) tell();
}

const subscribe = (tell: () => void) => {
  waiting.add(tell);
  return () => {
    waiting.delete(tell);
  };
};

/** The queue's page of `search` beside the report at `current`. */
export function ReportQueueBeside(props: QueueProps): ReactNode {
  const Queue = useSyncExternalStore(subscribe, () => queue);
  return Queue === undefined ? null : <Queue {...props} />;
}
