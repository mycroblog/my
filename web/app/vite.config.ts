// SPDX-License-Identifier: AGPL-3.0-only

import { fileURLToPath } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { themeReload } from "@my/design-system/theme-reload";
import react from "@vitejs/plugin-react";
import { defaultClientConditions, defineConfig } from "vite";
import { VitePWA } from "vite-plugin-pwa";
import { bundledLicenses } from "./vite-plugins/licenses.ts";
import { reactCompiler } from "./vite-plugins/react-compiler.ts";

/** Where the Go server embeds the build from (internal/interface/web, //go:embed all:dist). */
const embedDir = fileURLToPath(new URL("../../internal/interface/web/dist", import.meta.url));

/**
 * The license notices of shipped files that are not npm packages: the Unicode emoji data of the picker (ADR-0091 §1),
 * the Noto Color Emoji fonts (ADR-0091 §13) and the Noto Sans CJK and Noto Sans fonts (ADR-0009 §5).
 */
const licenseFiles = [
  fileURLToPath(new URL("../app-features/src/emoji/unicode/LICENSE-Unicode.txt", import.meta.url)),
  fileURLToPath(new URL("../design-system/src/fonts/emoji/OFL.txt", import.meta.url)),
  fileURLToPath(new URL("../design-system/src/fonts/cjk/OFL-NotoSansCJK.txt", import.meta.url)),
  fileURLToPath(new URL("../design-system/src/fonts/noto-sans/OFL-NotoSans.txt", import.meta.url)),
];

/**
 * The server that Vite's dev server passes the client API, the token endpoints and the server's own pages on to, so
 * that the app on http://localhost:5173 talks to it as on its own origin: the server of `docker compose up` unless
 * MY_SERVER names another.
 */
const server = process.env["MY_SERVER"] ?? "https://my.localhost";

/** What every entry loads with the page: the modules that bring the rest of its chunk along, as they import it. */
const baseModule =
  /[\\/](?:design-system[\\/]src[\\/](?:button|form-page|pressable-style|qr-frame)|app-features[\\/]src[\\/]locale|app[\\/]src[\\/]focus)\.tsx?$|^\0?vite[\\/]modulepreload-polyfill/;

/** A script of an npm package, of mykit or of a package of web/. */
const packageModule =
  /[\\/](?:node_modules|web[\\/][a-z-]+[\\/]src|pkg[\\/]mykit[\\/]ts[\\/]src)[\\/].*\.(?:[cm]?js|tsx?)$/;

/** Those that the app's chunk leaves out: web/app's own, the screens' names, and what the auth screens load too. */
const outsideApp = new RegExp(
  [
    /[\\/]web[\\/]app[\\/]/,
    /[\\/]app-features[\\/]src[\\/](?:settings|staff)[\\/]screen\.tsx$/,
    /[\\/](?:locale|messages[^\\/]*|strings)\.ts$/,
    /[\\/]app-features[\\/]src[\\/]mobile-sign-in\.ts$/,
    /[\\/]platform[\\/]src[\\/](?:one-time-code|passkeys|webauthn-json)\.ts$/,
  ]
    .map((part) => part.source)
    .join("|"),
);

// The build of the web client (ADR-0025 §1, §9, ADR-0028 §4): the Go server serves its own HTML shells and builds their
// <script> and <link> tags from the manifest, whose entries are index.html, the app, auth.html, the auth screens
// that a page load opens, and pay.html, the payment pages that a page load opens, so the build writes the manifest, with a relative base, into the directory Go embeds;
// web:build empties it first, and after the build adds web/brand, the inventory of the payment entry's scripts
// (scripts/payment-scripts.ts) and the list of the files' ETags (scripts/etags.ts). Every asset is a file of
// its own, since the shell's CSP allows no data: source. React Compiler runs through the plugin of vite-plugins/,
// which fails the build on a function it skips. The routes of src/routes compile into src/routeTree.gen.ts, which
// scripts/routes.ts also writes with the same options, each route's components in a chunk of their own; TanStack
// Router's plugin comes before React's. Tailwind builds the stylesheet of @my/design-system without its own optimizer,
// for the browsers of light-dark() (ADR-0025 §1), and on the dev server a change to a design token reloads its theme
// (themeReload of @my/design-system). The licenses/ of the build holds the notices of the npm packages and,
// through vite-plugins/licenses.ts, of the Unicode emoji data and the emoji and text fonts, each slice of which is an
// asset of its own. The condition @mycroblog/source reads @mycroblog/mykit (under @my/app-data) from its sources, which
// need no build. The Service Worker, sw/sw.ts, is built with the app's precache manifest into sw.js at the build's
// root (vite-plugin-pwa, below).
export default defineConfig({
  base: "./",
  plugins: [
    tanstackRouter({ target: "react", autoCodeSplitting: true }),
    react(),
    reactCompiler(),
    bundledLicenses(licenseFiles),
    tailwindcss({ optimize: false }),
    themeReload(),
    // The Service Worker (ADR-0028 §3): sw/sw.ts, built by vite-plugin-pwa's injectManifest with the precache manifest of
    // this build (https://vite-pwa-org.netlify.app/guide/inject-manifest.html) into sw.js at the build's root. Go writes
    // the Web App Manifest and the HTML, so the plugin writes neither and registers nothing: the app registers the
    // worker (@my/platform).
    VitePWA({
      strategies: "injectManifest",
      srcDir: "sw",
      filename: "sw.ts",
      manifest: false,
      injectRegister: false,
      // Absolute, unlike the build's relative base: the worker lives at /sw.js and controls the whole origin.
      base: "/",
      scope: "/",
      injectManifest: {
        // A classic script, which every browser registers.
        rollupFormat: "iife",
        // The worker's own conditions: @mycroblog/source as the app's, and its own notices of npm packages.
        buildPlugins: {
          vite: [
            {
              name: "my:sw-build",
              config: () => ({
                resolve: { conditions: ["@mycroblog/source", ...defaultClientConditions] },
                build: { license: { fileName: "licenses/npm-packages-sw.md" } },
              }),
            },
          ],
        },
        // The build's scripts, stylesheet and images; not its HTML (the worker precaches the server's shell at /home
        // instead) nor the auth screens' and the payment pages' files, which the app never loads, and not its fonts (tens of MB of splits),
        // which the worker caches as a page first uses them.
        globPatterns: ["**/*.{js,css,svg,png}"],
        globIgnores: [
          "index.html",
          "auth.html",
          "pay.html",
          "sw.js",
          "assets/auth-*.js",
          "assets/auth-*.css",
          "assets/pay-*.js",
          "assets/pay-*.css",
        ],
      },
    }),
  ],
  resolve: { conditions: ["@mycroblog/source", ...defaultClientConditions] },
  build: {
    outDir: embedDir,
    emptyOutDir: false,
    manifest: true,
    assetsInlineLimit: 0,
    cssTarget: ["chrome123", "firefox120", "safari17.5"],
    license: { fileName: "licenses/npm-packages.md" },
    rolldownOptions: {
      input: [
        fileURLToPath(new URL("index.html", import.meta.url)),
        fileURLToPath(new URL("auth.html", import.meta.url)),
        fileURLToPath(new URL("pay.html", import.meta.url)),
      ],
      output: {
        // Rolldown names each chunk of a group split by its screens after them all (shell~index~tags._tag~…).
        chunkFileNames: ({ name }) => `assets/${name.startsWith("shell~") ? "shell" : "[name]"}-[hash].js`,
        // Each locale's strings, of every package (its messages.<locale>.gen.ts, @my/i18n), in a chunk of its own,
        // locale-<tag>-<hash>.js: en's loaded with the page, the reader's on demand (each package's strings.ts). The
        // payment page, which loads nothing on demand, imports only its screens' strings (messages-pay.gen.ts).
        codeSplitting: {
          groups: [
            {
              debugName: "locale",
              name: (id) => {
                const locale = /[\\/]src[\\/]messages\.([A-Za-z0-9-]+)\.gen\.ts$/.exec(id)?.[1];
                return locale === undefined ? null : `locale-${locale}`;
              },
            },
            // The modules that the app loads with the page and its screens share, each a small chunk by default:
            // TanStack Router in a chunk of its own, which an update of the app leaves as it is, the packages under
            // web/app in three, by the entries that load them, and the shell's in a few, by the screens that share
            // them, so that a change to one renames fewer screens' chunks (ADR-0028 §15). Left out is what the auth and
            // the payment entries share, which would bring the app to their pages. A group that takes its modules'
            // dependencies along holds only what those entries load; the others take none. scripts/build-check.ts
            // refuses the import cycles that this could make, and holds the number of scripts each entry loads to a
            // budget, and the screens out of them.
            {
              name: "router",
              test: /[\\/]node_modules[\\/](?:@tanstack[\\/](?:react-router|router-core|history|react-store|store)[\\/]|use-sync-external-store[\\/].*with-selector)/,
              includeDependenciesRecursively: false,
            },
            // The parts of the design system that the entries load with the page, each with all it imports: what the
            // auth screens are built of, which every entry loads, and what the payment pages and the app load beside it.
            // A part that the auth or the payment screens place anew is named here, or their pages load the app's chunk.
            { name: "react", test: /[\\/]node_modules[\\/](?:react|react-dom|scheduler)[\\/]/ },
            { name: "base", test: baseModule },
            { name: "controls", test: /[\\/]design-system[\\/]src[\\/]placeholder\.tsx$/ },
            // What the app alone loads with the page and its screens share, of the packages under it. A change to it
            // renames every screen's chunk, so the modules that name the settings' and the staff's screens, whose
            // names change with each, are left out (the features' screen.tsx).
            {
              name: "app",
              test: (id) => packageModule.test(id) && !outsideApp.test(id),
              tags: ["$initial"],
              minShareCount: 2,
              includeDependenciesRecursively: false,
            },
            {
              name: "shell",
              test: /[\\/]web[\\/]app[\\/]src[\\/](?!(?:focus|limit|locale|messages|strings)[.-])/,
              tags: ["$initial"],
              minShareCount: 2,
              entriesAware: true,
              entriesAwareMergeThreshold: 20_000,
              includeDependenciesRecursively: false,
            },
          ],
        },
      },
    },
  },
  server: {
    // `my serve -dev-vite-origin http://localhost:5173` loads the client from here (CONTRIBUTING.md).
    port: 5173,
    strictPort: true,
    origin: "http://localhost:5173",
    proxy: Object.fromEntries(
      ["/api", "/oauth", "/auth", "/payments"].map((path) => [
        path,
        { target: server, changeOrigin: true, secure: false },
      ]),
    ),
  },
});
