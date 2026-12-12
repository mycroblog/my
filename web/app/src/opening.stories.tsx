// SPDX-License-Identifier: AGPL-3.0-only

// The page of an app whose server has not said yet whether the browser has a session (opening.tsx): held, with Try
// again; and while the server is asked anew.

import type { Meta, StoryObj } from "@storybook/react-vite";
import { OpeningHeld } from "./opening";

const meta = {
  title: "Opening",
  component: OpeningHeld,
  args: { onRetry: () => undefined, retrying: false },
  parameters: { layout: "fullscreen" },
} satisfies Meta<typeof OpeningHeld>;
export default meta;

type Story = StoryObj<typeof meta>;

export const Held: Story = {};
export const Retrying: Story = { args: { retrying: true } };
