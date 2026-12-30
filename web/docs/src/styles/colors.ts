// SPDX-License-Identifier: AGPL-3.0-only

// The colors of the product (@my/design-tokens) as custom properties on :root, which colors.css loads with @plugin.
// Every page of the site loads them: the design system's stylesheet, which declares them too, is the landing page's
// alone (landing.css).
import { properties } from "@my/design-tokens";

type PluginAPI = { addBase: (rules: Record<string, Record<string, string>>) => void };

const colors = Object.fromEntries(Object.entries(properties).filter(([name]) => name.startsWith("--color-")));

export default ({ addBase }: PluginAPI): void => {
  addBase({ ":root": colors });
};
