// SPDX-License-Identifier: AGPL-3.0-only

// A browser that can have Web Push and plays sounds, for the component tests of the app's routes: its notifications,
// which the reader allows when asked, its push manager behind a Service Worker, and its audio, none of which a
// simulation has. The same contract as the stand-in of the features' tests (web/app-features/src/test/browser.ts),
// which that package does not export; the stories' stand-in (push.samples.ts) replaces the parts of a real browser,
// and gives a simulation only the browsers that cannot have Web Push.

import { onTestFinished } from "bun:test";
import { writeDeviceValue } from "@my/platform";
import { pageAudio } from "./audio";

/** What the device keeps of the notification sound and of who closed the Web Push prompt. */
const kept = ["my:notification-sound", "my:notification-sound-kinds", "my:push-prompt-closed"];

/**
 * A device that keeps nothing of the notification sound or of the Web Push prompt when the test begins, and again
 * when it ends: a test process is one device for all its tests.
 */
export function quietDevice(): void {
  const forget = () => {
    for (const key of kept) writeDeviceValue(key, null);
  };
  forget();
  onTestFinished(forget);
}

/**
 * Gives the test a browser with notifications (allowed once the site asks, or from the start with `permission:
 * "granted"`, as on a device that subscribed before), a Service Worker, the Push API and audio, on a quiet device,
 * until the test ends; `sounds` is how many sounds it played.
 */
export function browserWithPush({ permission: before = "default" }: { permission?: NotificationPermission } = {}): {
  readonly sounds: number;
} {
  quietDevice();
  const audio = pageAudio();
  let permission: NotificationPermission = before;
  const endpoint = "https://push.example/s/test";
  const made = {
    endpoint,
    expirationTime: null,
    options: { userVisibleOnly: true, applicationServerKey: null },
    getKey: (name: string) =>
      name === "p256dh" ? new Uint8Array([4, 1, 2]).buffer : name === "auth" ? new Uint8Array([9, 9]).buffer : null,
    toJSON: () => ({ endpoint, expirationTime: null, keys: { p256dh: "BAEC", auth: "CQk" } }),
    unsubscribe: () => Promise.resolve(true),
  };
  let current: typeof made | null = null;
  class Registration {
    readonly active = {};
    readonly pushManager = {
      getSubscription: () => Promise.resolve(current),
      subscribe: () => {
        current = made;
        return Promise.resolve(current);
      },
    };
    showNotification() {
      return Promise.resolve();
    }
  }
  const registration = new Registration();
  const globals = {
    Notification: {
      get permission() {
        return permission;
      },
      requestPermission: () => {
        permission = "granted";
        return Promise.resolve(permission);
      },
    },
    ServiceWorkerRegistration: Registration,
    PushManager: function PushManager() {
      return undefined;
    },
  };
  Object.assign(globalThis, globals);
  // The browser's navigator, reached as a stub reaches it: only @my/platform reads the platform's globals in the app.
  const browser = Reflect.get(globalThis, "navigator") as object;
  Object.defineProperty(browser, "serviceWorker", {
    configurable: true,
    value: {
      ready: Promise.resolve(registration),
      controller: {},
      getRegistration: () => Promise.resolve(registration),
      register: () => Promise.resolve(registration),
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    },
  });
  onTestFinished(() => {
    for (const name of Object.keys(globals)) Reflect.deleteProperty(globalThis, name);
    Reflect.deleteProperty(browser, "serviceWorker");
  });
  return {
    get sounds() {
      return audio.sounds().length;
    },
  };
}
