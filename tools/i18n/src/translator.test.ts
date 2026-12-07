// SPDX-License-Identifier: AGPL-3.0-only
import { describe, expect, test } from "bun:test";
import { loadCatalog } from "./catalog";
import { createTranslator, fallbackChain } from "./translator";

const catalogs = loadCatalog();

describe("createTranslator", () => {
  test("formats en, ja and pseudo-locales", () => {
    expect(createTranslator(catalogs, "en")("server:config.errors", { count: 1 })).toBe("Found 1 configuration error.");
    expect(createTranslator(catalogs, "ja")("server:config.errors", { count: 1 })).toBe("設定エラーが1件あります。");
    expect(createTranslator(catalogs, "en-XA")("server:errors.not_found")).toStartWith("[Ŧħīş");
    expect(createTranslator(catalogs, "ar-XB")("server:errors.not_found")).toStartWith("‮");
  });

  test("groups digits by CLDR, as internal/i18n does: four-digit numbers stay whole in es", () => {
    expect(createTranslator(catalogs, "en")("server:config.errors", { count: 1234 })).toBe(
      "Found 1,234 configuration errors.",
    );
    expect(createTranslator(catalogs, "es")("server:config.errors", { count: 1234 })).toBe(
      "Se encontraron 1234 errores de configuración.",
    );
    expect(createTranslator(catalogs, "pt-BR")("server:config.errors", { count: 1234 })).toBe(
      "Foram encontrados 1.234 erros de configuração.",
    );
    expect(createTranslator(catalogs, "de")("server:config.errors", { count: 1234 })).toBe(
      "1.234 Konfigurationsfehler gefunden.",
    );
    expect(createTranslator(catalogs, "fr")("server:config.errors", { count: 1234 })).toBe(
      "1 234 erreurs de configuration détectées.",
    );
  });

  test("falls back along the locale chain to en", () => {
    expect(createTranslator(catalogs, "ja-JP")("server:errors.not_found")).toBe(
      "見つかりませんでした。削除されたか、リンクが間違っている可能性があります。リンクを確かめるか、前の画面に戻ってください。",
    );
    expect(createTranslator(catalogs, "it")("server:config.missing", { name: "MY_DATABASE" })).toBe(
      "The required setting MY_DATABASE is not set.",
    );
  });
});

describe("fallbackChain", () => {
  test("matches internal/i18n FallbackChain", () => {
    expect(fallbackChain("en")).toEqual(["en"]);
    expect(fallbackChain("ja-JP")).toEqual(["ja-JP", "ja", "en"]);
    expect(fallbackChain("zh-Hant-TW")).toEqual(["zh-Hant-TW", "zh-Hant", "zh-TW", "en"]);
    expect(fallbackChain("zh-HK")).toEqual(["zh-HK", "zh-TW", "en"]);
    expect(fallbackChain("zh-TW")).toEqual(["zh-TW", "en"]);
    expect(fallbackChain("zh-Hans-CN")).toEqual(["zh-Hans-CN", "zh-Hans", "zh-CN", "en"]);
    expect(fallbackChain("pt-PT")).toEqual(["pt-PT", "pt-BR", "en"]);
  });
});
