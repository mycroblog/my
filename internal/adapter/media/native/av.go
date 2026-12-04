// SPDX-License-Identifier: AGPL-3.0-only

package native

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/mycroblog/my/internal/app/media"
)

// InspectAV implements media.AVProcessor. It parses the whole container, which reads no
// samples, and so costs about as much as Remux without the copy.
func (p *Processor) InspectAV(ctx context.Context, data []byte, limits media.AVLimits) (media.AVProbe, error) {
	out, err := p.av(ctx, data, limits, nil)
	return out.AVProbe, err
}

// Remux implements media.AVProcessor.
func (p *Processor) Remux(ctx context.Context, data []byte, limits media.AVLimits) (media.AVOutput, error) {
	var buf bytes.Buffer
	// The output is no larger than the input, but for an MP4's moov moved to the front.
	buf.Grow(len(data))
	out, err := p.av(ctx, data, limits, &buf)
	if err != nil {
		return media.AVOutput{}, err
	}
	out.Data = buf.Bytes()
	return out, nil
}

// RemuxTo implements media.AVRemuxWriter: it writes the file to w as it goes, holding no copy.
func (p *Processor) RemuxTo(ctx context.Context, data []byte, limits media.AVLimits, w io.Writer) (media.AVOutput, error) {
	return p.av(ctx, data, limits, w)
}

// av inspects data and, with a w, writes the remuxed file to it.
func (p *Processor) av(ctx context.Context, data []byte, limits media.AVLimits, w io.Writer) (out media.AVOutput, err error) {
	if err := ctx.Err(); err != nil {
		return media.AVOutput{}, err
	}
	limits = limits.WithDefaults()
	if int64(len(data)) > limits.MaxBytes {
		return media.AVOutput{}, fmt.Errorf("%w: %d bytes, at most %d", media.ErrTooLarge, len(data), limits.MaxBytes)
	}
	select {
	case p.sem <- struct{}{}:
	case <-ctx.Done():
		return media.AVOutput{}, ctx.Err()
	}
	defer func() { <-p.sem }()
	defer func() {
		if r := recover(); r != nil {
			out, err = media.AVOutput{}, fmt.Errorf("%w: parser panicked: %v", media.ErrCorrupt, r)
		}
	}()
	switch media.SniffAV(data) {
	case media.FormatMP4:
		f, err := parseMP4(data, limits)
		if err != nil {
			return media.AVOutput{}, err
		}
		out = media.AVOutput{AVProbe: f.probe, Cover: f.cover}
		if w != nil {
			err = f.write(w, data)
		}
		return out, err
	case media.FormatWebM:
		f, err := parseWebM(data, limits)
		if err != nil {
			return media.AVOutput{}, err
		}
		out = media.AVOutput{AVProbe: f.probe}
		if w != nil {
			err = f.write(w)
		}
		return out, err
	case media.FormatMP3:
		return remuxMP3(data, limits, w)
	case media.FormatOgg:
		return remuxOgg(data, limits, w)
	default:
		return media.AVOutput{}, media.ErrUnsupportedFormat
	}
}
