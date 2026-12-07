// SPDX-License-Identifier: AGPL-3.0-only

// Files dropped on a part from outside the page (the composer's attachments). Only a drag that carries files counts: a
// drag of text, or of something of the page itself (a picture dragged within it), passes through untouched, to the
// editor that takes it. The handlers listen in the capture phase, so that a drop of files reaches the part before the
// editor inside it, which would write nothing of it. While a part takes drops, a drop of files anywhere else on the page
// is refused, so that the browser never leaves the app to open the file, unless something there took it first.

import { useEffect, useRef, useState, type DragEvent as ReactDragEvent } from "react";

/** Whether a drag carries files. */
const carriesFiles = (e: { dataTransfer: DataTransfer | null }) => e.dataTransfer?.types.includes("Files") === true;

export type FileDrop = {
  /** Files are dragged over the part. */
  over: boolean;
  /** The handlers of the part that files are dropped on. */
  handlers: {
    onDragEnterCapture: (e: ReactDragEvent<HTMLElement>) => void;
    onDragOverCapture: (e: ReactDragEvent<HTMLElement>) => void;
    onDragLeaveCapture: (e: ReactDragEvent<HTMLElement>) => void;
    onDropCapture: (e: ReactDragEvent<HTMLElement>) => void;
  };
};

/**
 * Files dragged over a part and dropped on it: whether they are over it now (`defaultOver`, a specimen's start), and
 * the handlers of the part. Dropped, they go to `onFiles` while it `takes` them; while it does not, a drop takes
 * nothing, the pointer saying so. The state goes as the drag leaves the part, is cancelled (Escape), or drops.
 */
export function useFileDrop({
  takes,
  onFiles,
  defaultOver = false,
}: {
  takes: boolean;
  onFiles: (files: File[]) => void;
  defaultOver?: boolean | undefined;
}): FileDrop {
  const [over, setOver] = useState(defaultOver);
  // A drag that started in the page (a picture of it) is the page's: its files are none of the reader's.
  const inPage = useRef(false);
  useEffect(() => {
    const start = () => {
      inPage.current = true;
    };
    const end = () => {
      inPage.current = false;
      setOver(false);
    };
    // A drop of files where nothing took it: refused, in place of the browser opening the file.
    const refuse = (e: DragEvent) => {
      if (inPage.current || e.defaultPrevented || !carriesFiles(e)) return;
      e.preventDefault();
      if (e.type === "drop") setOver(false);
      else if (e.dataTransfer) e.dataTransfer.dropEffect = "none";
    };
    window.addEventListener("dragstart", start);
    window.addEventListener("dragend", end);
    window.addEventListener("dragover", refuse);
    window.addEventListener("drop", refuse);
    return () => {
      window.removeEventListener("dragstart", start);
      window.removeEventListener("dragend", end);
      window.removeEventListener("dragover", refuse);
      window.removeEventListener("drop", refuse);
    };
  }, []);
  const ours = (e: ReactDragEvent<HTMLElement>) => !inPage.current && carriesFiles(e);
  return {
    over,
    handlers: {
      onDragEnterCapture: (e) => {
        if (!ours(e)) return;
        e.preventDefault();
        setOver(true);
      },
      onDragOverCapture: (e) => {
        if (!ours(e)) return;
        e.preventDefault();
        e.dataTransfer.dropEffect = takes ? "copy" : "none";
        setOver(true);
      },
      // Leaving for an element inside the part changes nothing. A leave toward nowhere (the drag cancelled, or out of
      // the window) ends it; where a browser names nowhere also between two elements, the next dragover, which comes
      // at once, brings it back.
      onDragLeaveCapture: (e) => {
        if (!ours(e)) return;
        const to = e.relatedTarget;
        if (to instanceof Node && e.currentTarget.contains(to)) return;
        setOver(false);
      },
      onDropCapture: (e) => {
        if (!ours(e)) return;
        e.preventDefault();
        e.stopPropagation();
        setOver(false);
        if (takes) {
          const files = Array.from(e.dataTransfer.files);
          if (files.length > 0) onFiles(files);
        }
      },
    },
  };
}
