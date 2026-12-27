// SPDX-License-Identifier: AGPL-3.0-only

package i18n

import (
	"testing"

	"golang.org/x/text/language"
)

func TestLanguageFilterKeeps(t *testing.T) {
	hans := []string{"zh", "zh-CN", "zh-SG", "zh-Hans", "zh-Hans-CN", "zh-Hans-TW"}
	hant := []string{"zh-TW", "zh-HK", "zh-MO", "zh-Hant", "zh-Hant-TW", "zh-Hant-HK"}
	for _, tc := range []struct {
		chosen     []string
		keeps, not []string
	}{
		{[]string{"zh"}, hans, hant},
		{[]string{"zh-CN"}, hans, hant},
		{[]string{"zh-Hans"}, hans, append([]string{"zh-Latn", "yue", "ja"}, hant...)},
		{[]string{"zh-TW"}, hant, hans},
		{[]string{"zh-Hant"}, hant, append([]string{"zh-Latn"}, hans...)},
		{[]string{"zh-CN", "zh-HK"}, append(append([]string{}, hans...), hant...), []string{"zh-Latn", "ja"}},
		{[]string{"pt-BR"}, []string{"pt", "pt-PT", "pt-BR", "pt-Latn-AO", "pt-AO-1990"}, []string{"es", "gl"}},
		{[]string{"es"}, []string{"es", "es-419", "es-MX"}, []string{"pt"}},
		{[]string{"de"}, []string{"de", "de-1996", "de-AT", "de-CH-1901"}, []string{"gsw"}},
		{[]string{"ja"}, []string{"ja", "ja-JP"}, []string{"ja-Latn", "zh"}},
		{[]string{"sr"}, []string{"sr", "sr-RS", "sr-Cyrl-ME"}, []string{"sr-Latn", "sr-ME", "hr"}},
		{[]string{"sr-Latn"}, []string{"sr-Latn", "sr-Latn-RS", "sr-ME"}, []string{"sr", "sr-RS", "sr-Cyrl"}},
		{[]string{"und"}, nil, []string{"en", "ja"}},
		{nil, []string{"en", "ja", "zh-Hant"}, nil},
	} {
		f := NewLanguageFilter(tc.chosen)
		for _, tag := range append(tc.keeps, "und") {
			if !f.Keeps(tag) {
				t.Errorf("%v leaves out %q", tc.chosen, tag)
			}
		}
		for _, tag := range tc.not {
			if f.Keeps(tag) {
				t.Errorf("%v keeps %q", tc.chosen, tag)
			}
		}
	}
}

// TestLanguageFilterIsTheLikelyScript compares the lists of the filter with what they stand for, over
// each language with some regions, scripts, and variants.
func TestLanguageFilterIsTheLikelyScript(t *testing.T) {
	var tags []string
	for _, base := range []string{"az", "en", "ja", "kk", "mn", "pa", "pt", "sr", "ug", "uz", "yue", "zh"} {
		tags = append(tags, base)
		for _, rest := range []string{"US", "CN", "TW", "MN", "PK", "IR", "AF", "ME", "TR", "001", "Latn", "Arab", "Cyrl-MN", "Hant", "Hans-HK"} {
			if tag := Canonicalize(base + "-" + rest); tag != "" {
				tags = append(tags, tag)
			}
		}
	}
	type key struct {
		base   language.Base
		script language.Script
	}
	keyOf := func(tag string) key {
		parsed := language.MustParse(tag)
		base, _ := parsed.Base()
		script, _ := parsed.Script()
		return key{base, script}
	}
	for _, chosen := range tags {
		f := NewLanguageFilter([]string{chosen})
		for _, tag := range tags {
			if got, want := f.Keeps(tag), keyOf(tag) == keyOf(chosen); got != want {
				t.Errorf("%q keeps %q = %v, want %v", chosen, tag, got, want)
			}
		}
	}
}
