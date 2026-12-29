// SPDX-License-Identifier: AGPL-3.0-only

// Package plugin is the media.Processor that delegates Process and Remux to an operator's plugins, so that heavy
// conversion runs on another machine (ADR-0146 §11, §13). Each kind of file has its own plugin: Process of an image goes to
// the media_image plugin, and Remux to the media_video or the media_audio plugin as the built-in processor reads the file.
// A kind without a plugin stays on the built-in processor. Inspect, InspectAV, and Preview never call a plugin: they run in
// the request of an upload and on the read path of the media proxy, which take no plugin's delay. Placeholder, which a job
// calls, goes to the plugin of images, and to the built-in processor while that plugin does not implement it.
//
// The plugin of images may accept AVIF, HEIC, and APNG, which the server never decodes. It declares them through Describe,
// which Run calls at start and every DescribeInterval; Inspect accepts a file in one of those formats when the last
// declaration names it and media.InspectExtended passes it, and never calls the plugin. Without a declaration, after
// unimplemented, or after a failed call, Inspect accepts the built-in formats only, and reads an APNG as a still PNG.
//
// The plugin of videos may convert HEVC to H.264 the same way: it declares the codec through Describe, InspectAV accepts an
// HEVC video that the built-in processor read within the limits (a *media.CodecError) when the last declaration names the
// codec, and Remux sends it to that plugin and requires H.264 back. Without that declaration HEVC stays refused.
//
// The plugin of videos may also make a still of a video, which the built-in processor cannot: it declares Frame through
// Describe, and MakeFrame, which only a job calls, makes none without that declaration.
//
// The bodies travel in a stream of chunks both ways, half-duplex: the server sends the head and the file, closes its side,
// and reads the plugin's head and its outputs. The output is untrusted (ADR-0019 §8): the server detects the format of
// each output from its content, checks it with the built-in processor under the same limits, and checks that it fits its
// box. ContentType and Extension come from the detected format, never from the plugin. An output that breaks a rule is
// media.ErrCorrupt, and one larger than its part or the limits is media.ErrTooLarge, so that media.Rejected marks the file
// as failed as the built-in processor's rejections do. A failure of the call is a temporary one, which the job retries.
//
// The port takes and returns whole files, so the server holds the input and the outputs in memory as with the built-in
// processor, and no more: every output is read into a buffer of its declared size, which the limits bound first.
package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/mycroblog/my/internal/adapter/plugin/client"
	mediav1 "github.com/mycroblog/my/internal/adapter/plugin/gen/my/plugin/media/v1"
	"github.com/mycroblog/my/internal/adapter/plugin/gen/my/plugin/media/v1/mediav1connect"
	"github.com/mycroblog/my/internal/app/media"
)

// ChunkSize is the most bytes of a body in one message (ADR-0146 §13).
const ChunkSize = 1 << 20

// DescribeInterval is how often Run asks the plugins of images and videos again which formats and codecs they accept.
const DescribeInterval = 5 * time.Minute

// Options configure a Processor.
type Options struct {
	// Builtin is the server's own processor. It answers InspectAV, Preview, and Inspect of the built-in formats, checks
	// every input in them before the call, and checks every output after it. Required.
	Builtin media.Processor
	// CoverMaxBytes bounds the cover picture of Remux, which the server later processes as an image: the image limit of
	// the settings. Zero or less is media.DefaultMaxBytes.
	CoverMaxBytes int64
	// Image, Video, and Audio reach the plugins of images, of videos, and of audio-only files. A nil one leaves that
	// kind to Builtin. At least one is required.
	Image, Video, Audio *client.Conn
	// DescribeInterval is how often Run calls Describe. Zero or less is DescribeInterval.
	DescribeInterval time.Duration
}

// Processor is the media.Processor of the plugins. It is safe for concurrent use.
type Processor struct {
	// image, video, and audio are nil for a kind that builtin processes.
	image, video, audio mediav1connect.MediaServiceClient
	builtin             media.Processor
	coverMax            int64
	interval            time.Duration
	// declared is the last declaration of the plugin of images, nil before the first one and after a failed call.
	declared atomic.Pointer[[]media.Format]
	// codecs is the last declaration of the plugin of videos, likewise.
	codecs atomic.Pointer[[]string]
	// frames is whether the plugin of videos declared Frame, likewise; false after it answered Frame with unimplemented,
	// until the next Describe.
	frames atomic.Pointer[bool]
	// noPlaceholder is set when the plugin of images answered Placeholder with unimplemented, until the next Describe.
	noPlaceholder atomic.Bool
}

var (
	_ media.Processor  = (*Processor)(nil)
	_ media.FrameMaker = (*Processor)(nil)
)

// New returns the Processor that reaches the plugins through the Conns of o. It makes no call.
func New(o Options) (*Processor, error) {
	if o.Builtin == nil {
		return nil, errors.New("media plugin: the built-in processor is required")
	}
	if o.Image == nil && o.Video == nil && o.Audio == nil {
		return nil, errors.New("media plugin: a plugin of images, videos, or audio files is required")
	}
	if o.CoverMaxBytes <= 0 {
		o.CoverMaxBytes = media.DefaultMaxBytes
	}
	if o.DescribeInterval <= 0 {
		o.DescribeInterval = DescribeInterval
	}
	return &Processor{
		image: serviceOf(o.Image), video: serviceOf(o.Video), audio: serviceOf(o.Audio),
		builtin: o.Builtin, coverMax: o.CoverMaxBytes, interval: o.DescribeInterval,
	}, nil
}

// Run calls Describe at once and then every Options.DescribeInterval until ctx ends. Without a plugin of images or of
// videos it returns at once. The server runs it in the background while it serves.
func (p *Processor) Run(ctx context.Context) {
	if p.image == nil && p.video == nil {
		return
	}
	t := time.NewTicker(p.interval)
	defer t.Stop()
	for {
		_ = p.Describe(ctx) // a failure leaves the built-in formats, and the client counts it
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Describe asks the plugin of images which formats it accepts beyond the built-in ones and keeps the answer for Inspect:
// the AVIF, HEIC, and APNG that it names. It asks the plugin of videos which codecs it converts, and keeps the HEVC that
// it names for InspectAV, and whether it makes frames, for MakesFrames. An answer of unimplemented declares none. A failed call forgets the last declaration of that
// plugin, so that the built-in formats and codecs alone are accepted until a call succeeds, and returns the failure, which
// a retry may overcome. A kind without a plugin is not asked.
func (p *Processor) Describe(ctx context.Context) error {
	return errors.Join(p.describeImages(ctx), p.describeVideos(ctx))
}

// describeImages is Describe of the plugin of images.
func (p *Processor) describeImages(ctx context.Context) error {
	if p.image == nil {
		return nil
	}
	p.noPlaceholder.Store(false) // a plugin that did not implement Placeholder may have since
	res, err := p.image.Describe(ctx, &mediav1.DescribeRequest{})
	if connect.CodeOf(err) == connect.CodeUnimplemented {
		p.declared.Store(&[]media.Format{})
		return nil
	}
	if err != nil {
		p.declared.Store(nil)
		return failed(err)
	}
	accepted := []media.Format{}
	for _, f := range res.GetInputFormats() {
		if mf := format(f); mf.Extended() && !slices.Contains(accepted, mf) {
			accepted = append(accepted, mf)
		}
	}
	p.declared.Store(&accepted)
	return nil
}

// describeVideos is Describe of the plugin of videos.
func (p *Processor) describeVideos(ctx context.Context) error {
	if p.video == nil {
		return nil
	}
	res, err := p.video.Describe(ctx, &mediav1.DescribeRequest{})
	if connect.CodeOf(err) == connect.CodeUnimplemented {
		p.codecs.Store(&[]string{})
		p.frames.Store(new(false))
		return nil
	}
	if err != nil {
		p.codecs.Store(nil)
		p.frames.Store(nil)
		return failed(err)
	}
	converted := []string{}
	for _, c := range res.GetInputVideoCodecs() {
		if name := videoCodecs[c]; name != "" && !slices.Contains(converted, name) {
			converted = append(converted, name)
		}
	}
	p.codecs.Store(&converted)
	p.frames.Store(new(res.GetFrames()))
	return nil
}

// videoCodecs are the codecs a plugin of videos may declare, by the names of media.AVProbe.VideoCodec.
var videoCodecs = map[mediav1.VideoCodec]string{
	mediav1.VideoCodec_VIDEO_CODEC_HEVC: media.CodecHEVC,
}

// converts reports whether the last declaration of the plugin of videos names codec.
func (p *Processor) converts(codec string) bool {
	d := p.codecs.Load()
	return p.video != nil && d != nil && slices.Contains(*d, codec)
}

// accepts reports whether the last declaration of the plugin of images names f.
func (p *Processor) accepts(f media.Format) bool {
	d := p.declared.Load()
	return d != nil && slices.Contains(*d, f)
}

// serviceOf returns the client of the media service on conn, or nil without conn.
func serviceOf(conn *client.Conn) mediav1connect.MediaServiceClient {
	if conn == nil {
		return nil
	}
	return mediav1connect.NewMediaServiceClient(conn.RPC)
}

// Inspect implements media.Processor: a file in a format that the plugin of images declared and only it decodes is checked
// from its headers by media.InspectExtended, and every other file by the built-in processor, which refuses AVIF and HEIC
// and reads an APNG as a still PNG. It never calls the plugin.
func (p *Processor) Inspect(ctx context.Context, data []byte, limits media.Limits) (media.Probe, error) {
	if f := media.Sniff(data); f.Extended() && p.image != nil && p.accepts(f) {
		if err := ctx.Err(); err != nil {
			return media.Probe{}, err
		}
		return media.InspectExtended(data, limits)
	}
	return p.builtin.Inspect(ctx, data, limits)
}

// InspectAV implements media.AVProcessor with the built-in processor, which also reads an HEVC video within the limits:
// such a file is accepted when the last declaration of the plugin of videos names its codec. It never calls the plugin.
func (p *Processor) InspectAV(ctx context.Context, data []byte, limits media.AVLimits) (media.AVProbe, error) {
	probe, err := p.builtin.InspectAV(ctx, data, limits)
	if ce, ok := errors.AsType[*media.CodecError](err); ok && p.converts(ce.Probe.VideoCodec) {
		return ce.Probe, nil
	}
	return probe, err
}

// inspectRemux inspects data before Remux as InspectAV does, and reports whether the plugin of videos must convert its
// codec. A video in a codec that only that plugin converts, met before any declaration, first waits for Describe, since a
// job may wait for the plugin; with no declaration of the codec then, it stays refused.
func (p *Processor) inspectRemux(ctx context.Context, data []byte, limits media.AVLimits) (media.AVProbe, bool, error) {
	probe, err := p.builtin.InspectAV(ctx, data, limits)
	ce, ok := errors.AsType[*media.CodecError](err)
	if !ok || p.video == nil {
		return probe, false, err
	}
	if p.codecs.Load() == nil {
		if derr := p.describeVideos(ctx); derr != nil {
			return media.AVProbe{}, false, derr
		}
	}
	if !p.converts(ce.Probe.VideoCodec) {
		return media.AVProbe{}, false, err
	}
	return ce.Probe, true, nil
}

// Preview implements media.Processor with the built-in processor.
func (p *Processor) Preview(ctx context.Context, data []byte, limits media.Limits, sizes media.Sizes, req media.Request) (media.Variant, error) {
	return p.builtin.Preview(ctx, data, limits, sizes, req)
}

// Placeholder implements media.Processor: the plugin of images reads the dimensions and the blurhash, which the server
// checks as it checks the head of Process. While that plugin answers it with unimplemented, until the next Describe, and
// without a plugin of images, the built-in processor makes it, and Process does for an AVIF or HEIC image, which the
// built-in processor does not decode.
func (p *Processor) Placeholder(ctx context.Context, data []byte, limits media.Limits, sizes media.Sizes, req media.Request) (media.Placeholder, error) {
	if p.image != nil && !p.noPlaceholder.Load() {
		out, err := p.placeholder(ctx, data, limits, sizes, req)
		if connect.CodeOf(err) != connect.CodeUnimplemented {
			return out, err
		}
		p.noPlaceholder.Store(true)
	}
	if f := media.Sniff(data); p.image != nil && (f == media.FormatAVIF || f == media.FormatHEIC) {
		out, err := p.Process(ctx, data, limits, sizes, req)
		return media.Placeholder{Width: out.Width, Height: out.Height, Blurhash: out.Blurhash}, err
	}
	return p.builtin.Placeholder(ctx, data, limits, sizes, req)
}

// placeholder calls Placeholder of the plugin of images with the head of Process.
func (p *Processor) placeholder(ctx context.Context, data []byte, limits media.Limits, sizes media.Sizes, req media.Request) (media.Placeholder, error) {
	probe, head, err := p.processHead(ctx, data, limits, sizes, req)
	if err != nil {
		return media.Placeholder{}, err
	}
	stream, err := p.image.Placeholder(ctx)
	if err != nil {
		return media.Placeholder{}, failed(err)
	}
	err = send(data,
		func() error {
			return stream.Send(&mediav1.PlaceholderRequest{Message: &mediav1.PlaceholderRequest_Head{Head: head}})
		},
		func(chunk []byte) error {
			return stream.Send(&mediav1.PlaceholderRequest{Message: &mediav1.PlaceholderRequest_Chunk{Chunk: chunk}})
		},
		func() error { return nil })
	if err != nil {
		_, _ = stream.CloseAndReceive() // ends the call and gives back its turn
		return media.Placeholder{}, failed(err)
	}
	res, err := stream.CloseAndReceive()
	if err != nil {
		return media.Placeholder{}, failed(eof(err))
	}
	if err := outcome(res.GetOutcome()); err != nil {
		return media.Placeholder{}, err
	}
	w, h := int(res.GetWidth()), int(res.GetHeight())
	if err := checkHead(probe, w, h, res.GetBlurhash()); err != nil {
		return media.Placeholder{}, err
	}
	return media.Placeholder{Width: w, Height: h, Blurhash: res.GetBlurhash()}, nil
}

var purposes = map[media.Purpose]mediav1.Purpose{
	media.PurposeAttachment: mediav1.Purpose_PURPOSE_ATTACHMENT,
	media.PurposeAvatar:     mediav1.Purpose_PURPOSE_AVATAR,
	media.PurposeHeader:     mediav1.Purpose_PURPOSE_HEADER,
	media.PurposeEmoji:      mediav1.Purpose_PURPOSE_EMOJI,
}

// Process implements media.Processor: Inspect checks data, the plugin of images makes the variants, and the server checks
// them. A file in a format that only the plugin decodes, met before any declaration, first waits for Describe, since a job
// may wait for the plugin. Without a plugin of images, the built-in processor does all of it.
func (p *Processor) Process(ctx context.Context, data []byte, limits media.Limits, sizes media.Sizes, req media.Request) (media.Output, error) {
	if p.image == nil {
		return p.builtin.Process(ctx, data, limits, sizes, req)
	}
	limits, sizes = limits.WithDefaults(), sizes.WithDefaults()
	if !req.Purpose.Valid() {
		req.Purpose = media.PurposeAttachment
	}
	probe, head, err := p.processHead(ctx, data, limits, sizes, req)
	if err != nil {
		return media.Output{}, err
	}
	boxes := sizes.For(req.Purpose)

	stream, err := p.image.Process(ctx)
	if err != nil {
		return media.Output{}, failed(err)
	}
	defer func() { _ = stream.Close() }()
	err = send(data,
		func() error {
			return stream.Send(&mediav1.ProcessRequest{Message: &mediav1.ProcessRequest_Head{Head: head}})
		},
		func(chunk []byte) error {
			return stream.Send(&mediav1.ProcessRequest{Message: &mediav1.ProcessRequest_Chunk{Chunk: chunk}})
		},
		stream.CloseSend)
	if err != nil {
		return media.Output{}, failed(err)
	}

	first, err := stream.Receive()
	if err != nil {
		return media.Output{}, failed(eof(err))
	}
	result := first.GetHead()
	if err := outcome(result.GetOutcome()); err != nil {
		return media.Output{}, err
	}
	parts, err := receive(func() (message, error) {
		res, err := stream.Receive()
		if err != nil {
			return message{}, err
		}
		switch m := res.GetMessage().(type) {
		case *mediav1.ProcessResponse_Part:
			return message{part: m.Part}, nil
		case *mediav1.ProcessResponse_Chunk:
			return message{chunk: m.Chunk, isChunk: true}, nil
		}
		return message{}, fmt.Errorf("%w: a second head or an empty message", errUnexpected)
	}, 2*limits.MaxBytes, func(o mediav1.Output) (int64, bool) {
		if o >= mediav1.Output_OUTPUT_STILL_SMALL && o <= mediav1.Output_OUTPUT_ANIMATED_LARGE {
			return limits.MaxBytes, true
		}
		return 0, false
	})
	if err != nil {
		return media.Output{}, err
	}
	return p.output(ctx, probe, result, parts, limits, boxes, req.Purpose)
}

// processHead inspects data before a call to the plugin of images and returns its probe and the head of the call. A file
// in a format that only the plugin decodes, met before any declaration, first waits for Describe, since a job may wait for
// the plugin.
func (p *Processor) processHead(ctx context.Context, data []byte, limits media.Limits, sizes media.Sizes, req media.Request) (media.Probe, *mediav1.ProcessHead, error) {
	limits, sizes = limits.WithDefaults(), sizes.WithDefaults()
	if !req.Purpose.Valid() {
		req.Purpose = media.PurposeAttachment
	}
	if media.Sniff(data).Extended() && p.declared.Load() == nil {
		if err := p.Describe(ctx); err != nil {
			return media.Probe{}, nil, err
		}
	}
	probe, err := p.Inspect(ctx, data, limits)
	if err != nil {
		return media.Probe{}, nil, err
	}
	boxes := sizes.For(req.Purpose)
	head := &mediav1.ProcessHead{
		Limits:  imageLimits(limits),
		Purpose: purposes[req.Purpose],
		Small:   box(boxes.Small), Medium: box(boxes.Medium), Large: box(boxes.Large),
		FocusX: req.FocusX, FocusY: req.FocusY,
		Size: int64(len(data)),
	}
	return probe, head, nil
}

// checkHead checks the dimensions and the blurhash that the plugin answered for an image of probe: the dimensions are those
// of the image either way, as its EXIF orientation may turn it.
func checkHead(probe media.Probe, w, h int, blurhash string) error {
	if (w != probe.Width || h != probe.Height) && (w != probe.Height || h != probe.Width) {
		return fmt.Errorf("media plugin: %w: the dimensions %d×%d are not those of the image, %d×%d either way", media.ErrCorrupt, w, h, probe.Width, probe.Height)
	}
	if !validBlurhash(blurhash) {
		return fmt.Errorf("media plugin: %w: the blurhash is not one", media.ErrCorrupt)
	}
	return nil
}

// output checks what the plugin returned for an image of probe and makes the Output of it.
func (p *Processor) output(ctx context.Context, probe media.Probe, result *mediav1.ProcessResult, parts map[mediav1.Output]received,
	limits media.Limits, boxes media.Boxes, purpose media.Purpose,
) (media.Output, error) {
	w, h := int(result.GetWidth()), int(result.GetHeight())
	if err := checkHead(probe, w, h, result.GetBlurhash()); err != nil {
		return media.Output{}, err
	}
	large := []media.Format{media.FormatJPEG, media.FormatPNG}
	if purpose == media.PurposeEmoji {
		large = []media.Format{media.FormatPNG}
	}
	webp := []media.Format{media.FormatWebP}
	out := media.Output{Width: w, Height: h, Blurhash: result.GetBlurhash()}
	var err error
	for _, v := range []struct {
		output  mediav1.Output
		into    *media.Variant
		formats []media.Format
		box     media.Box
	}{
		{mediav1.Output_OUTPUT_STILL_SMALL, &out.Still.Small, webp, boxes.Small},
		{mediav1.Output_OUTPUT_STILL_MEDIUM, &out.Still.Medium, webp, boxes.Medium},
		{mediav1.Output_OUTPUT_STILL_LARGE, &out.Still.Large, large, boxes.Large},
	} {
		if *v.into, err = p.variant(ctx, parts, v.output, v.formats, v.box, limits, false); err != nil {
			return media.Output{}, err
		}
	}
	_, small := parts[mediav1.Output_OUTPUT_ANIMATED_SMALL]
	_, medium := parts[mediav1.Output_OUTPUT_ANIMATED_MEDIUM]
	_, big := parts[mediav1.Output_OUTPUT_ANIMATED_LARGE]
	if !small && !medium && !big {
		// A plugin may leave an animation still: its still variants show the first frame.
		return out, nil
	}
	out.Animated = new(media.Variants)
	for _, v := range []struct {
		output  mediav1.Output
		into    *media.Variant
		formats []media.Format
		box     media.Box
	}{
		{mediav1.Output_OUTPUT_ANIMATED_SMALL, &out.Animated.Small, webp, boxes.Small},
		{mediav1.Output_OUTPUT_ANIMATED_MEDIUM, &out.Animated.Medium, webp, boxes.Medium},
		{mediav1.Output_OUTPUT_ANIMATED_LARGE, &out.Animated.Large, []media.Format{media.FormatGIF}, boxes.Large},
	} {
		if *v.into, err = p.variant(ctx, parts, v.output, v.formats, v.box, limits, true); err != nil {
			return media.Output{}, err
		}
	}
	return out, nil
}

// variant checks one image output: its detected format is the one its part declares and one the port allows, the
// built-in processor accepts it under the limits, its dimensions are those its part declares, and it fits its box. A
// moving output must have two frames at least, as the built-in processor counts them in it: the frames of the input do
// not decide, since only the plugin decodes some inputs.
func (p *Processor) variant(ctx context.Context, parts map[mediav1.Output]received, o mediav1.Output, formats []media.Format, b media.Box, limits media.Limits, moving bool) (media.Variant, error) {
	r, ok := parts[o]
	if !ok {
		return media.Variant{}, fmt.Errorf("media plugin: %w: no %s", media.ErrCorrupt, name(o))
	}
	f := media.Sniff(r.data)
	if f == "" || f != format(r.part.GetFormat()) || !slices.Contains(formats, f) {
		return media.Variant{}, fmt.Errorf("media plugin: %w: the %s is %s, declared %s", media.ErrCorrupt, name(o), describe(f), r.part.GetFormat())
	}
	probe, err := p.builtin.Inspect(ctx, r.data, limits)
	if err != nil {
		return media.Variant{}, rejectOutput(o, err)
	}
	if probe.Width != int(r.part.GetWidth()) || probe.Height != int(r.part.GetHeight()) {
		return media.Variant{}, fmt.Errorf("media plugin: %w: the %s is %d×%d, declared %d×%d", media.ErrCorrupt, name(o), probe.Width, probe.Height, r.part.GetWidth(), r.part.GetHeight())
	}
	if !fits(probe.Width, probe.Height, b) {
		return media.Variant{}, fmt.Errorf("media plugin: %w: the %s, %d×%d, is outside its box", media.ErrCorrupt, name(o), probe.Width, probe.Height)
	}
	if moving && probe.Frames < 2 {
		return media.Variant{}, fmt.Errorf("media plugin: %w: the %s has one frame", media.ErrCorrupt, name(o))
	}
	return media.Variant{Data: r.data, ContentType: f.ContentType(), Extension: extension(f), Width: probe.Width, Height: probe.Height}, nil
}

// RemuxTo implements media.AVRemuxWriter: the built-in processor writes the file to w as it goes
// when no plugin of its kind remuxes it; a plugin's output, which arrives whole, is written after
// it is checked.
func (p *Processor) RemuxTo(ctx context.Context, data []byte, limits media.AVLimits, w io.Writer) (media.AVOutput, error) {
	in, _, err := p.inspectRemux(ctx, data, limits.WithDefaults())
	if err != nil {
		return media.AVOutput{}, err
	}
	service := p.audio
	if in.Kind == media.AVVideo {
		service = p.video
	}
	if service == nil {
		return media.RemuxTo(ctx, p.builtin, data, limits, w)
	}
	out, err := p.Remux(ctx, data, limits)
	if err != nil {
		return media.AVOutput{}, err
	}
	if _, err := w.Write(out.Data); err != nil {
		return media.AVOutput{}, err
	}
	out.Data = nil
	return out, nil
}

// Remux implements media.AVProcessor: the built-in processor inspects data, the plugin of its kind (video or audio)
// remuxes it, and the built-in processor reads the output again, which gives the probe of the result. Without a plugin of
// its kind, the built-in processor does all of it. A video whose codec the plugin of videos declared comes back from it in
// H.264, or the output is media.ErrCorrupt.
func (p *Processor) Remux(ctx context.Context, data []byte, limits media.AVLimits) (media.AVOutput, error) {
	limits = limits.WithDefaults()
	in, convert, err := p.inspectRemux(ctx, data, limits)
	if err != nil {
		return media.AVOutput{}, err
	}
	service, avKind := p.audio, mediav1.AVKind_AV_KIND_AUDIO
	if in.Kind == media.AVVideo {
		service, avKind = p.video, mediav1.AVKind_AV_KIND_VIDEO
	}
	if service == nil {
		return p.builtin.Remux(ctx, data, limits)
	}
	stream, err := service.Remux(ctx)
	if err != nil {
		return media.AVOutput{}, failed(err)
	}
	defer func() { _ = stream.Close() }()
	head := &mediav1.RemuxHead{
		Limits: &mediav1.AVLimits{
			MaxBytes: limits.MaxBytes, MaxVideoDurationMs: limits.MaxVideoDuration.Milliseconds(),
			MaxAudioDurationMs: limits.MaxAudioDuration.Milliseconds(), MaxPixels: limits.MaxPixels, MaxFrameRate: limits.MaxFrameRate,
		},
		Size: int64(len(data)),
		Kind: avKind,
	}
	err = send(data,
		func() error {
			return stream.Send(&mediav1.RemuxRequest{Message: &mediav1.RemuxRequest_Head{Head: head}})
		},
		func(chunk []byte) error {
			return stream.Send(&mediav1.RemuxRequest{Message: &mediav1.RemuxRequest_Chunk{Chunk: chunk}})
		},
		stream.CloseSend)
	if err != nil {
		return media.AVOutput{}, failed(err)
	}

	first, err := stream.Receive()
	if err != nil {
		return media.AVOutput{}, failed(eof(err))
	}
	if err := outcome(first.GetHead().GetOutcome()); err != nil {
		return media.AVOutput{}, err
	}
	parts, err := receive(func() (message, error) {
		res, err := stream.Receive()
		if err != nil {
			return message{}, err
		}
		switch m := res.GetMessage().(type) {
		case *mediav1.RemuxResponse_Part:
			return message{part: m.Part}, nil
		case *mediav1.RemuxResponse_Chunk:
			return message{chunk: m.Chunk, isChunk: true}, nil
		}
		return message{}, fmt.Errorf("%w: a second head or an empty message", errUnexpected)
	}, limits.MaxBytes+p.coverMax, func(o mediav1.Output) (int64, bool) {
		switch o {
		case mediav1.Output_OUTPUT_AV_BODY:
			return limits.MaxBytes, true
		case mediav1.Output_OUTPUT_AV_COVER:
			return p.coverMax, true
		}
		return 0, false
	})
	if err != nil {
		return media.AVOutput{}, err
	}

	body, ok := parts[mediav1.Output_OUTPUT_AV_BODY]
	if !ok {
		return media.AVOutput{}, fmt.Errorf("media plugin: %w: no %s", media.ErrCorrupt, name(mediav1.Output_OUTPUT_AV_BODY))
	}
	if f := media.SniffAV(body.data); f != in.Format || f != format(body.part.GetFormat()) {
		return media.AVOutput{}, fmt.Errorf("media plugin: %w: the remuxed file is %s, declared %s, from %s", media.ErrCorrupt, describe(f), body.part.GetFormat(), in.Format)
	}
	probe, err := p.builtin.InspectAV(ctx, body.data, limits)
	if err != nil {
		return media.AVOutput{}, rejectOutput(mediav1.Output_OUTPUT_AV_BODY, err)
	}
	if probe.Kind != in.Kind {
		return media.AVOutput{}, fmt.Errorf("media plugin: %w: the remuxed file is %s, from %s", media.ErrCorrupt, probe.Kind, in.Kind)
	}
	if convert && probe.VideoCodec != "h264" {
		return media.AVOutput{}, fmt.Errorf("media plugin: %w: the converted video is %s, not h264", media.ErrCorrupt, probe.VideoCodec)
	}
	out := media.AVOutput{AVProbe: probe, Data: body.data}
	if cover, ok := parts[mediav1.Output_OUTPUT_AV_COVER]; ok {
		// The port leaves the cover unchecked, for the caller to process as an image; only its declaration must hold.
		if f := media.Sniff(cover.data); f != format(cover.part.GetFormat()) {
			return media.AVOutput{}, fmt.Errorf("media plugin: %w: the cover is %s, declared %s", media.ErrCorrupt, describe(f), cover.part.GetFormat())
		}
		out.Cover = cover.data
	}
	return out, nil
}

// MakesFrames implements media.FrameMaker with the last declaration of the plugin of videos. Before any, and after a
// failed Describe, it asks the plugin, since a job may wait for it. Without a plugin of videos it reports false.
func (p *Processor) MakesFrames(ctx context.Context) (bool, error) {
	if p.video == nil {
		return false, nil
	}
	d := p.frames.Load()
	if d == nil {
		if err := p.describeVideos(ctx); err != nil {
			return false, err
		}
		d = p.frames.Load()
	}
	return d != nil && *d, nil
}

// MakeFrame implements media.FrameMaker: the plugin of videos takes the frame, and the server checks it as any output,
// and that its aspect ratio is that of the dimensions the plugin answered for the video. data must be an MP4 or a WebM;
// nothing else of it is checked, since the plugin may read codecs that the built-in processor does not.
func (p *Processor) MakeFrame(ctx context.Context, data []byte, limits media.Limits, b media.Box) (media.Frame, error) {
	if ok, err := p.MakesFrames(ctx); err != nil || !ok {
		if err == nil {
			err = media.ErrNoFrames
		}
		return media.Frame{}, err
	}
	if f := media.SniffAV(data); f != media.FormatMP4 && f != media.FormatWebM {
		return media.Frame{}, fmt.Errorf("media plugin: %w: no video to take a frame of", media.ErrUnsupportedFormat)
	}
	out, err := p.frame(ctx, data, limits.WithDefaults(), b)
	if connect.CodeOf(err) == connect.CodeUnimplemented {
		p.frames.Store(new(false))
		return media.Frame{}, fmt.Errorf("%w: %w", media.ErrNoFrames, err)
	}
	return out, err
}

// frame calls Frame of the plugin of videos.
func (p *Processor) frame(ctx context.Context, data []byte, limits media.Limits, b media.Box) (media.Frame, error) {
	stream, err := p.video.Frame(ctx)
	if err != nil {
		return media.Frame{}, failed(err)
	}
	defer func() { _ = stream.Close() }()
	head := &mediav1.FrameHead{Limits: imageLimits(limits), Box: box(b), Size: int64(len(data))}
	err = send(data,
		func() error {
			return stream.Send(&mediav1.FrameRequest{Message: &mediav1.FrameRequest_Head{Head: head}})
		},
		func(chunk []byte) error {
			return stream.Send(&mediav1.FrameRequest{Message: &mediav1.FrameRequest_Chunk{Chunk: chunk}})
		},
		stream.CloseSend)
	if err != nil {
		return media.Frame{}, failed(err)
	}

	first, err := stream.Receive()
	if err != nil {
		return media.Frame{}, failed(eof(err))
	}
	result := first.GetHead()
	if err := outcome(result.GetOutcome()); err != nil {
		return media.Frame{}, err
	}
	parts, err := receive(func() (message, error) {
		res, err := stream.Receive()
		if err != nil {
			return message{}, err
		}
		switch m := res.GetMessage().(type) {
		case *mediav1.FrameResponse_Part:
			return message{part: m.Part}, nil
		case *mediav1.FrameResponse_Chunk:
			return message{chunk: m.Chunk, isChunk: true}, nil
		}
		return message{}, fmt.Errorf("%w: a second head or an empty message", errUnexpected)
	}, limits.MaxBytes, func(o mediav1.Output) (int64, bool) {
		return limits.MaxBytes, o == mediav1.Output_OUTPUT_FRAME
	})
	if err != nil {
		return media.Frame{}, err
	}
	v, err := p.variant(ctx, parts, mediav1.Output_OUTPUT_FRAME, []media.Format{media.FormatJPEG, media.FormatPNG}, b, limits, false)
	if err != nil {
		return media.Frame{}, err
	}
	w, h := int(result.GetWidth()), int(result.GetHeight())
	if w <= 0 || h <= 0 || !sameAspect(v.Width, v.Height, w, h) {
		return media.Frame{}, fmt.Errorf("media plugin: %w: the frame is %d×%d, of a video of %d×%d", media.ErrCorrupt, v.Width, v.Height, w, h)
	}
	return media.Frame{Data: v.Data, Width: w, Height: h}, nil
}

// frameRounding is how many pixels each side of a frame may be off the exact scaling of its video: encoders of video
// round the sides to even numbers.
const frameRounding = 2

// sameAspect reports whether w × h is vw × vh scaled, with each side within frameRounding: whether one scale is within
// (w ± frameRounding)/vw and (h ± frameRounding)/vh.
func sameAspect(w, h, vw, vh int) bool {
	d := int64(w)*int64(vh) - int64(h)*int64(vw)
	return max(d, -d) <= frameRounding*(int64(vw)+int64(vh))
}

const maxInt32 = 1<<31 - 1

// imageLimits are the limits of an image in the messages of the protocol.
func imageLimits(l media.Limits) *mediav1.Limits {
	return &mediav1.Limits{
		MaxBytes: l.MaxBytes, MaxSide: int32(min(l.MaxSide, maxInt32)), //nolint:gosec // bounded by min
		MaxPixels: l.MaxPixels, MaxFrames: int32(min(l.MaxFrames, maxInt32)), //nolint:gosec // bounded by min
	}
}

func box(b media.Box) *mediav1.Box {
	return &mediav1.Box{
		MaxPixels: b.MaxPixels,
		Width:     int32(min(b.Width, maxInt32)), Height: int32(min(b.Height, maxInt32)), //nolint:gosec // bounded by min
		Crop: b.Crop,
	}
}

// fits reports whether w × h is within the box. A box crops or scales, and never enlarges, so an output that fits it is
// never larger than it.
func fits(w, h int, b media.Box) bool {
	switch {
	case b.MaxPixels > 0:
		return int64(w)*int64(h) <= b.MaxPixels
	case b.Width <= 0 || b.Height <= 0:
		return true
	}
	return w <= b.Width && h <= b.Height
}

var errUnexpected = errors.New("an unexpected message")

// send sends the head, data in chunks of ChunkSize, and closes the request side. An error that wraps io.EOF means the
// plugin ended the call: its own error, which the response holds, is what matters, so send stops there with no error.
func send(data []byte, head func() error, chunk func([]byte) error, closeSend func() error) error {
	if err := head(); err != nil {
		return stopped(err)
	}
	for off := 0; off < len(data); off += ChunkSize {
		if err := chunk(data[off:min(off+ChunkSize, len(data))]); err != nil {
			return stopped(err)
		}
	}
	return stopped(closeSend())
}

func stopped(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// eof turns the end of a response with no message into a failure.
func eof(err error) error {
	if errors.Is(err, io.EOF) {
		return errors.New("the plugin answered nothing")
	}
	return err
}

// failed is a failure of the call, which the job retries: the client keeps no text of the plugin's in err.
func failed(err error) error { return fmt.Errorf("media plugin: %w", err) }

// errTemporary is the plugin's own temporary failure.
var errTemporary = errors.New("the plugin failed for now")

// outcome returns the error of a head's outcome, or nil for OUTCOME_OK. A rejection is the port's; anything else, an
// empty head and a value the server does not know included, is a temporary failure (ADR-0146 §10).
func outcome(o mediav1.Outcome) error {
	var err error
	switch o {
	case mediav1.Outcome_OUTCOME_OK:
		return nil
	case mediav1.Outcome_OUTCOME_UNSUPPORTED_FORMAT:
		err = media.ErrUnsupportedFormat
	case mediav1.Outcome_OUTCOME_UNSUPPORTED_CODEC:
		err = media.ErrUnsupportedCodec
	case mediav1.Outcome_OUTCOME_TOO_LARGE:
		err = media.ErrTooLarge
	case mediav1.Outcome_OUTCOME_DIMENSIONS:
		err = media.ErrDimensions
	case mediav1.Outcome_OUTCOME_CORRUPT:
		err = media.ErrCorrupt
	case mediav1.Outcome_OUTCOME_TOO_LONG:
		err = media.ErrTooLong
	case mediav1.Outcome_OUTCOME_TEMPORARY:
		err = errTemporary
	default:
		return fmt.Errorf("media plugin: the outcome is %d, which is not a result", int32(o))
	}
	return fmt.Errorf("media plugin: %w", err)
}

// rejectOutput returns the error of an output that the built-in processor did not accept: too large is media.ErrTooLarge,
// any other rejection is media.ErrCorrupt, and a failure such as an ended context stays what it is.
func rejectOutput(o mediav1.Output, err error) error {
	switch {
	case errors.Is(err, media.ErrTooLarge):
		return fmt.Errorf("media plugin: the %s: %w", name(o), err)
	case media.Rejected(err):
		return fmt.Errorf("media plugin: %w: the %s: %w", media.ErrCorrupt, name(o), err)
	}
	return err
}

// message is one message of a response after its head.
type message struct {
	part    *mediav1.Part
	chunk   []byte
	isChunk bool
}

// received is one output and what its part declared.
type received struct {
	part *mediav1.Part
	data []byte
}

// receive reads the outputs to the end of the response. Each output comes once, with a part that declares its size, and
// then chunks that add up to it. It stops reading at the first output larger than its part, its own limit, or what is
// left of budget, with media.ErrTooLarge, and allocates each output only after its size passed those limits.
func receive(next func() (message, error), budget int64, limit func(mediav1.Output) (int64, bool)) (map[mediav1.Output]received, error) {
	parts := map[mediav1.Output]received{}
	var current *received
	complete := func() error {
		if current != nil && int64(len(current.data)) != current.part.GetSize() {
			return fmt.Errorf("media plugin: %w: the %s has %d bytes, declared %d", media.ErrCorrupt, name(current.part.GetOutput()), len(current.data), current.part.GetSize())
		}
		if current != nil {
			parts[current.part.GetOutput()] = *current
		}
		current = nil
		return nil
	}
	for {
		m, err := next()
		switch {
		case errors.Is(err, io.EOF):
			if err := complete(); err != nil {
				return nil, err
			}
			return parts, nil
		case errors.Is(err, errUnexpected):
			return nil, fmt.Errorf("media plugin: %w: %w", media.ErrCorrupt, err)
		case err != nil:
			return nil, failed(err)
		}
		if m.isChunk {
			if current == nil {
				return nil, fmt.Errorf("media plugin: %w: a chunk before any part", media.ErrCorrupt)
			}
			if int64(len(current.data))+int64(len(m.chunk)) > current.part.GetSize() {
				return nil, fmt.Errorf("media plugin: %w: the %s is longer than its declared %d bytes", media.ErrTooLarge, name(current.part.GetOutput()), current.part.GetSize())
			}
			current.data = append(current.data, m.chunk...)
			continue
		}
		if err := complete(); err != nil {
			return nil, err
		}
		o, size := m.part.GetOutput(), m.part.GetSize()
		most, ok := limit(o)
		if _, seen := parts[o]; !ok || seen {
			return nil, fmt.Errorf("media plugin: %w: an output %s that this call does not make, or a second one", media.ErrCorrupt, o)
		}
		if size <= 0 {
			return nil, fmt.Errorf("media plugin: %w: the %s is empty", media.ErrCorrupt, name(o))
		}
		if size > most || size > budget {
			return nil, fmt.Errorf("media plugin: %w: the %s is %d bytes, over its limit of %d", media.ErrTooLarge, name(o), size, min(most, budget))
		}
		budget -= size
		current = &received{part: m.part, data: make([]byte, 0, size)}
	}
}

var formats = map[mediav1.Format]media.Format{
	mediav1.Format_FORMAT_JPEG: media.FormatJPEG,
	mediav1.Format_FORMAT_PNG:  media.FormatPNG,
	mediav1.Format_FORMAT_GIF:  media.FormatGIF,
	mediav1.Format_FORMAT_WEBP: media.FormatWebP,
	mediav1.Format_FORMAT_MP4:  media.FormatMP4,
	mediav1.Format_FORMAT_WEBM: media.FormatWebM,
	mediav1.Format_FORMAT_MP3:  media.FormatMP3,
	mediav1.Format_FORMAT_OGG:  media.FormatOgg,
	mediav1.Format_FORMAT_AVIF: media.FormatAVIF,
	mediav1.Format_FORMAT_HEIC: media.FormatHEIC,
	mediav1.Format_FORMAT_APNG: media.FormatAPNG,
}

// format returns the format of an enum value; "" for none the server knows.
func format(f mediav1.Format) media.Format { return formats[f] }

func describe(f media.Format) string {
	if f == "" {
		return "no known format"
	}
	return string(f)
}

// extension returns the file name extension of an image format, as the built-in processor writes it.
func extension(f media.Format) string {
	if f == media.FormatJPEG {
		return "jpg"
	}
	return string(f)
}

// name returns the words of an output for an error.
func name(o mediav1.Output) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimPrefix(o.String(), "OUTPUT_")), "_", " ") + " output"
}

const blurhashChars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz#$%*+,-.:;=?@[]^_{|}~"

// validBlurhash reports whether h is a blurhash: base 83, with the length that its first character's components give.
func validBlurhash(h string) bool {
	if len(h) < 6 {
		return false
	}
	for _, c := range h {
		if !strings.ContainsRune(blurhashChars, c) {
			return false
		}
	}
	size := strings.IndexByte(blurhashChars, h[0])
	nx, ny := size%9+1, size/9+1
	return len(h) == 4+2*nx*ny
}
