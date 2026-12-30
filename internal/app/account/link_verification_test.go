// SPDX-License-Identifier: AGPL-3.0-only

package account_test

import (
	"testing"

	"github.com/mycroblog/my/internal/app/account"
)

func TestFieldLink(t *testing.T) {
	for value, want := range map[string]string{
		`<p><a href="https://a.example/?x=1&amp;y=2" rel="me"><span>a.example</span></a> </p>`: "https://a.example/?x=1&y=2",
		`<p>My site: <a href="https://a.example">a.example</a></p>`:                            "",
		`<p><a href="https://a.example">a</a> <a href="https://b.example">b</a></p>`:           "",
		`<p><a href="http://a.example">a</a></p>`:                                              "",
		`<p><a href="https://bank.example@a.example">a</a></p>`:                                "",
		`<p><a href="https://a.example/@bob" class="u-url mention">@bob</a></p>`:               "",
		`<p>she/her</p>`: "",
		``:               "",
	} {
		if got := account.FieldLink(value); got != want {
			t.Errorf("FieldLink(%s) = %q, want %q", value, got, want)
		}
	}
}
