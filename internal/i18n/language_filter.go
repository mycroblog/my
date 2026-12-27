// SPDX-License-Identifier: AGPL-3.0-only

package i18n

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/language"
)

// LanguageFilter keeps the texts in some languages. It compares language and script, so that the
// ways to tag one language are one: a tag without a script has the likely one of CLDR's likely
// subtags for its language and region ("zh", "zh-CN" and "zh-Hans-CN" are zh and Hans, "zh-TW" and
// "zh-HK" are zh and Hant, "pt" and "pt-BR" are pt and Latn). The zero value keeps every language,
// and "und" is always kept.
//
// Its lists say the same to SQL, which knows no likely subtags. The head of a tag is its first two
// subtags ("zh-Hant" of "zh-Hant-TW"). A tag is kept when its head is in Heads, or when its
// language is in Bases, its second subtag is no script, and its head is not in OtherRegions.
type LanguageFilter struct {
	// Limited is false when every language is kept.
	Limited bool
	// Heads are the heads kept whatever follows them.
	Heads []string
	// Bases are the languages kept in their likely script.
	Bases []string
	// OtherRegions are the heads with a region that has another likely script than its language.
	OtherRegions []string
}

// NewLanguageFilter returns the filter that keeps the languages of tags, canonical BCP 47 tags
// (Canonicalize); none keeps every language.
func NewLanguageFilter(tags []string) LanguageFilter {
	f := LanguageFilter{Limited: len(tags) > 0, Heads: nil, Bases: nil, OtherRegions: nil}
	for _, tag := range tags {
		t, err := language.Parse(tag)
		if err != nil || tag == "und" {
			continue
		}
		base, _ := t.Base()
		script, _ := t.Script()
		likely, regions := likelyScripts(base)
		f.Heads = append(f.Heads, base.String()+"-"+script.String())
		if script == likely {
			f.Bases = append(f.Bases, base.String())
		}
		for _, r := range regions {
			if script == likely {
				f.OtherRegions = append(f.OtherRegions, r.head)
			} else if script == r.script {
				f.Heads = append(f.Heads, r.head)
			}
		}
	}
	for _, list := range []*[]string{&f.Heads, &f.Bases, &f.OtherRegions} {
		slices.Sort(*list)
		*list = slices.Compact(*list)
	}
	return f
}

// Keeps reports whether f keeps a text in the language of tag, a canonical BCP 47 tag.
func (f LanguageFilter) Keeps(tag string) bool {
	if !f.Limited || tag == "und" {
		return true
	}
	base, rest, _ := strings.Cut(tag, "-")
	second, _, _ := strings.Cut(rest, "-")
	head := base + "-" + second
	if slices.Contains(f.Heads, head) {
		return true
	}
	// Four letters are a script, in title case; a variant of four characters starts with a digit.
	isScript := len(second) == 4 && second[0] >= 'A' && second[0] <= 'Z'
	return slices.Contains(f.Bases, base) && !isScript && !slices.Contains(f.OtherRegions, head)
}

// regionScript is the likely script of a language in a region, where it is not that of the language.
type regionScript struct {
	head   string
	script language.Script
}

type baseScripts struct {
	likely  language.Script
	regions []regionScript
}

// scriptsOfBases holds the baseScripts of each language asked for, which never change.
var scriptsOfBases sync.Map

// likelyScripts returns the likely script of base, and the regions where it is another one.
func likelyScripts(base language.Base) (language.Script, []regionScript) {
	if v, ok := scriptsOfBases.Load(base); ok {
		s := v.(baseScripts)
		return s.likely, s.regions
	}
	likely, _ := language.Make(base.String()).Script()
	s := baseScripts{likely: likely, regions: nil}
	for _, r := range regions() {
		t, err := language.Compose(base, r)
		if err != nil {
			continue
		}
		if script, _ := t.Script(); script != likely {
			s.regions = append(s.regions, regionScript{head: base.String() + "-" + r.String(), script: script})
		}
	}
	scriptsOfBases.Store(base, s)
	return s.likely, s.regions
}

// regions returns every region that a tag can name: the two letters of ISO 3166-1 and the three
// digits of UN M.49.
var regions = sync.OnceValue(func() []language.Region {
	var out []language.Region
	add := func(code string) {
		if r, err := language.ParseRegion(code); err == nil && r.String() == code {
			out = append(out, r)
		}
	}
	for a := 'A'; a <= 'Z'; a++ {
		for b := 'A'; b <= 'Z'; b++ {
			add(string([]rune{a, b}))
		}
	}
	for n := range 1000 {
		add(fmt.Sprintf("%03d", n))
	}
	return out
})
