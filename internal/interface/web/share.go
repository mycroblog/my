// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// PathShare is the web client's share page (ADR-0028 §3): another site links to it with the post's
// title, text and URL in the query, and an installed client receives the shares of other apps
// there, posted as the manifest's share target declares.
const PathShare = "/share"

// The fields of a share, the same in the share page's query and in the share target's form.
const (
	shareTitle = "title"
	shareText  = "text"
	shareURL   = "url"
)

// shareFieldMax is the most a text field of a posted share may hold; a longer one is cut there.
const shareFieldMax = 16 << 10

// shareBodyMax is the most of a posted share's body the server reads.
const shareBodyMax = 1 << 20

// shareTarget is the manifest's Web Share Target (https://w3c.github.io/web-share-target/). An
// installed client is offered in the system's share sheet, which posts the share to PathShare.
type shareTarget struct {
	Action  string            `json:"action"`
	Method  string            `json:"method"`
	Enctype string            `json:"enctype"`
	Params  shareTargetParams `json:"params"`
}

type shareTargetParams struct {
	Title string            `json:"title"`
	Text  string            `json:"text"`
	URL   string            `json:"url"`
	Files []shareTargetFile `json:"files"`
}

type shareTargetFile struct {
	Name   string   `json:"name"`
	Accept []string `json:"accept"`
}

// manifestShareTarget is the share target of every instance: text, links, and the media a post can
// carry. The service worker receives the share, files included; each file is checked as any upload is.
var manifestShareTarget = shareTarget{
	Action: PathShare, Method: http.MethodPost, Enctype: "multipart/form-data",
	Params: shareTargetParams{
		Title: shareTitle, Text: shareText, URL: shareURL,
		Files: []shareTargetFile{{Name: "media", Accept: []string{"image/*", "video/*", "audio/*"}}},
	},
}

// serveShareTarget answers a share posted to PathShare that no service worker took, as after a sign
// out deleted it: it leads to the share page with the share's title, text and URL, by 303. The
// files are left out: without the worker nothing could keep them for the page. A body that is not
// the form leads to the share page empty.
func (h *Handler) serveShareTarget(w http.ResponseWriter, r *http.Request) {
	// The fields come before the files in the share sheets' forms; what lies past this is not read.
	r.Body = http.MaxBytesReader(w, r.Body, shareBodyMax)
	q := url.Values{}
	if mr, err := shareForm(r); err == nil {
		readShareFields(mr, q)
	}
	target := PathShare
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// shareForm is the multipart reader of a posted share.
func shareForm(r *http.Request) (*multipart.Reader, error) {
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		return nil, errors.New("web: a share is not multipart/form-data")
	}
	return multipart.NewReader(r.Body, params["boundary"]), nil
}

// readShareFields puts the share's title, text and URL into q, each the first of its name, cut at
// shareFieldMax; every other part, the files among them, is passed over unread.
func readShareFields(mr *multipart.Reader, q url.Values) {
	for {
		part, err := mr.NextPart()
		if err != nil {
			return
		}
		name := part.FormName()
		if (name == shareTitle || name == shareText || name == shareURL) && part.FileName() == "" && !q.Has(name) {
			b, err := io.ReadAll(io.LimitReader(part, shareFieldMax))
			if err == nil {
				// A character the cut split is left out whole.
				for i := 0; len(b) == shareFieldMax-i && i < utf8.UTFMax-1; i++ {
					if r, size := utf8.DecodeLastRune(b); r != utf8.RuneError || size != 1 {
						break
					}
					b = b[:len(b)-1]
				}
				if v := strings.TrimSpace(string(b)); v != "" {
					q.Set(name, v)
				}
			}
		}
		_ = part.Close()
	}
}
