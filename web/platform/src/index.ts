// SPDX-License-Identifier: AGPL-3.0-only

// What the browser, the PWA and the OS can do, and their differences (ADR-0025 §2, ADR-0028 §17). Only this package
// reads navigator and the platform's globals (restrict/platform-globals refuses them elsewhere); the others ask it
// whether something can be done, and hold the screen for when it cannot.

export { clearCaches } from "./caches";
export { keepCharacterKeys, readCharacterKeys, watchCharacterKeys } from "./character-keys";
export { keepShortcutKeys, readShortcutKeys, watchShortcutKeys } from "./shortcut-keys";
export { keepComposerOnScreen, readComposerOnScreen, watchComposerOnScreen } from "./composer-on-screen";
export { isOnline, watchOnline } from "./connection";
export { readDeviceValue, writeDeviceValue } from "./device-values";
export { runsOnMobile } from "./device";
export { forgetTabValues, readTabValue, writeTabValue } from "./tab-values";
export { namesCommandKey } from "./keyboard";
export { watchKeyboardInset } from "./keyboard-inset";
export { browserLanguages } from "./languages";
export { audioInputs, audioOutputs, mediaDevices, watchMediaDevices, type AudioDevice } from "./media";
export {
  followMotionChoice,
  keepMotionChoice,
  readMotionChoice,
  reducesMotion,
  watchMotionChoice,
  type MotionChoice,
} from "./motion";
export { oneTimeCodeField } from "./one-time-code";
export { holdUnload, isPageVisible, watchPageHide, watchPageReturn } from "./page";
export {
  createPasskey,
  getPasskey,
  PasskeyError,
  passkeyUsernameField,
  supportsPasskeyAutofill,
  supportsPasskeys,
  type PasskeyFailure,
  type PasskeyJSON,
} from "./passkeys";
export {
  followPictureSizeChoice,
  keepPictureSizeChoice,
  readPictureSizeChoice,
  watchPictureSizeChoice,
  type PictureSizeChoice,
} from "./picture-size";
export {
  askNotificationPermission,
  notificationPermission,
  pushNeedsInstall,
  registerServiceWorker,
  showAppBadge,
  subscribePush,
  supportsPush,
  takeUpdate,
  watchNotificationPermission,
  type NotificationPermissionState,
  type PushSubscriptionData,
} from "./push";
export { copyText, shareLink, type ShareOutcome } from "./share";
export { takeSharedFiles } from "./shared-files";
export { drawSvgPictures, type SvgPictureSpec } from "./svg-picture";
export { adoptStyleSheet } from "./style-sheet";
export { playHandSound, playSound, trySound } from "./sound";
export { joinTabGroup, type TabGroup } from "./tabs";
export { followThemeChoice, keepThemeChoice, readThemeChoice, watchThemeChoice, type ThemeChoice } from "./theme";
export {
  browserName,
  browserTranslatorAvailability,
  hasBrowserTranslator,
  needsActivation,
  openBrowserTranslator,
  type BrowserTranslator,
  type TranslatorAvailability,
} from "./translator";
export { settleSkippedTransitions, supportsViewTransitions } from "./transitions";
export { videoFrame } from "./video-frame";
