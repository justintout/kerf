package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
	"github.com/justintout/kerf/internal/platform"
	_ "golang.org/x/image/webp"
)

type cachedImage struct {
	op      paint.ImageOp
	size    image.Point
	anim    *gifAnim
	err     error
	loading bool
}

// gifAnim composites multi-frame GIFs on demand onto a single working canvas so
// long animations stay low-memory while honoring sub-frame bounds, disposal
// methods, per-frame delays, and loop counts.
type gifAnim struct {
	gif           *gif.GIF
	size          image.Point
	delays        []time.Duration
	frameEnds     []time.Duration
	totalDuration time.Duration
	loopCount     int // 0 = forever, -1 = once, >0 = loopCount+1 plays

	started    bool
	startTime  time.Time
	curIdx     int
	canvas     *image.RGBA
	prevCanvas *image.RGBA
	curImg     *image.RGBA
	curOp      paint.ImageOp
}

func gifFrameDelay(delayCentisec int) time.Duration {
	// Match browser convention: 0ms and 10ms delays default to 100ms to prevent spin loops.
	if delayCentisec <= 1 {
		return 100 * time.Millisecond
	}
	return time.Duration(delayCentisec) * 10 * time.Millisecond
}

func gifCanvasSize(g *gif.GIF) image.Point {
	w, h := g.Config.Width, g.Config.Height
	if w <= 0 || h <= 0 {
		for _, fr := range g.Image {
			if fr.Bounds().Max.X > w {
				w = fr.Bounds().Max.X
			}
			if fr.Bounds().Max.Y > h {
				h = fr.Bounds().Max.Y
			}
		}
	}
	return image.Pt(w, h)
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}

func newGIFAnim(g *gif.GIF) *gifAnim {
	sz := gifCanvasSize(g)
	delays := make([]time.Duration, len(g.Image))
	frameEnds := make([]time.Duration, len(g.Image))
	var total time.Duration
	for i := range g.Image {
		d := 0
		if i < len(g.Delay) {
			d = g.Delay[i]
		}
		dur := gifFrameDelay(d)
		delays[i] = dur
		total += dur
		frameEnds[i] = total
	}
	a := &gifAnim{
		gif:           g,
		size:          sz,
		delays:        delays,
		frameEnds:     frameEnds,
		totalDuration: total,
		loopCount:     g.LoopCount,
		curIdx:        -1,
		canvas:        image.NewRGBA(image.Rect(0, 0, sz.X, sz.Y)),
	}
	a.advanceTo(0)
	return a
}

func (a *gifAnim) advanceTo(targetIdx int) {
	if targetIdx < 0 || targetIdx >= len(a.gif.Image) || targetIdx == a.curIdx {
		return
	}
	if targetIdx < a.curIdx {
		clear(a.canvas.Pix)
		a.curIdx = -1
	}
	for i := a.curIdx + 1; i <= targetIdx; i++ {
		src := a.gif.Image[i]
		disposal := byte(gif.DisposalNone)
		if i < len(a.gif.Disposal) {
			disposal = a.gif.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			if a.prevCanvas == nil {
				a.prevCanvas = image.NewRGBA(a.canvas.Bounds())
			}
			copy(a.prevCanvas.Pix, a.canvas.Pix)
		}

		draw.Draw(a.canvas, src.Bounds(), src, src.Bounds().Min, draw.Over)
		if i == targetIdx {
			snap := cloneRGBA(a.canvas)
			a.curImg = snap
			a.curOp = paint.NewImageOp(snap)
		}

		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(a.canvas, src.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(a.canvas.Pix, a.prevCanvas.Pix)
		}
	}
	a.curIdx = targetIdx
}

func (a *gifAnim) frameAt(now time.Time) (paint.ImageOp, time.Time) {
	if now.IsZero() {
		return a.curOp, time.Time{}
	}
	if !a.started {
		a.started = true
		a.startTime = now
		a.advanceTo(0)
		return a.curOp, now.Add(a.delays[0])
	}

	elapsed := now.Sub(a.startTime)
	if elapsed < 0 {
		elapsed = 0
	}

	maxPlays := 0 // 0 means loop forever
	if a.loopCount < 0 {
		maxPlays = 1
	} else if a.loopCount > 0 {
		maxPlays = a.loopCount + 1
	}
	if maxPlays > 0 {
		maxDur := a.totalDuration * time.Duration(maxPlays)
		if elapsed >= maxDur {
			a.advanceTo(len(a.gif.Image) - 1)
			return a.curOp, time.Time{}
		}
	}

	cycles := elapsed / a.totalDuration
	inCycle := elapsed % a.totalDuration
	idx := sort.Search(len(a.frameEnds), func(i int) bool {
		return a.frameEnds[i] > inCycle
	})
	if idx >= len(a.gif.Image) {
		idx = len(a.gif.Image) - 1
	}
	a.advanceTo(idx)

	if maxPlays > 0 && int(cycles) == maxPlays-1 && idx == len(a.gif.Image)-1 {
		return a.curOp, time.Time{}
	}

	nextAt := a.startTime.Add(cycles*a.totalDuration + a.frameEnds[idx])
	if !nextAt.After(now) {
		nextAt = now.Add(time.Millisecond)
	}
	return a.curOp, nextAt
}

func decodeImageReader(r io.ReadSeeker) (*cachedImage, error) {
	var hdr [6]byte
	n, _ := io.ReadFull(r, hdr[:])
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	if n == 6 && (string(hdr[:]) == "GIF87a" || string(hdr[:]) == "GIF89a") {
		g, err := gif.DecodeAll(r)
		if err != nil {
			return nil, err
		}
		if len(g.Image) == 0 {
			return nil, fmt.Errorf("empty gif")
		}
		if len(g.Image) == 1 {
			sz := gifCanvasSize(g)
			canvas := image.NewRGBA(image.Rect(0, 0, sz.X, sz.Y))
			src := g.Image[0]
			draw.Draw(canvas, src.Bounds(), src, src.Bounds().Min, draw.Over)
			return &cachedImage{
				op:   paint.NewImageOp(canvas),
				size: sz,
			}, nil
		}
		anim := newGIFAnim(g)
		return &cachedImage{
			op:   anim.curOp,
			size: anim.size,
			anim: anim,
		}, nil
	}

	img, _, err := image.Decode(r)
	if err != nil {
		return nil, err
	}
	return &cachedImage{
		op:   paint.NewImageOp(img),
		size: img.Bounds().Size(),
	}, nil
}

func decodeImageFile(path string) (*cachedImage, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return decodeImageReader(f)
}

const maxRemoteImageBytes = 16 << 20 // 16 MiB

func decodeImageURL(rawURL string) (*cachedImage, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "kerf")
	resp, err := doc.RemoteHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxRemoteImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxRemoteImageBytes {
		return nil, fmt.Errorf("image exceeds %d MB limit", maxRemoteImageBytes>>20)
	}
	return decodeImageReader(bytes.NewReader(data))
}

// ImageCache decodes local and remote PNG/JPEG/GIF/WebP files asynchronously so Frame 1 never blocks.
type ImageCache struct {
	mu      sync.RWMutex
	entries map[string]*cachedImage
	onReady func()
}

func newImageCache(onReady func()) *ImageCache {
	return &ImageCache{
		entries: make(map[string]*cachedImage),
		onReady: onReady,
	}
}

func (c *ImageCache) Get(baseDir, src string) *cachedImage {
	isRemote := doc.IsRemoteURL(src)
	key := src
	if !isRemote {
		full := platform.NormalizePath(src)
		if !filepath.IsAbs(full) && baseDir != "" {
			full = filepath.Join(baseDir, full)
		}
		key = filepath.Clean(full)
	}

	c.mu.RLock()
	if ent, ok := c.entries[key]; ok {
		c.mu.RUnlock()
		return ent
	}
	c.mu.RUnlock()

	c.mu.Lock()
	if ent, ok := c.entries[key]; ok {
		c.mu.Unlock()
		return ent
	}
	ent := &cachedImage{loading: true}
	c.entries[key] = ent
	c.mu.Unlock()

	go func() {
		var (
			decoded *cachedImage
			err     error
		)
		if isRemote {
			decoded, err = decodeImageURL(key)
		} else {
			decoded, err = decodeImageFile(key)
		}
		c.finish(key, decoded, err)
	}()

	return ent
}

func (c *ImageCache) finish(path string, decoded *cachedImage, err error) {
	c.mu.Lock()
	if err != nil {
		c.entries[path] = &cachedImage{err: err}
	} else {
		c.entries[path] = decoded
	}
	c.mu.Unlock()
	if c.onReady != nil {
		c.onReady()
	}
}

func layoutImageBlock(
	gtx layout.Context,
	fonts *FontSet,
	th config.Theme,
	cache *ImageCache,
	baseDir string,
	sourceURL string,
	blk doc.Block,
) layout.Dimensions {
	imgSrc := blk.ImageSrc
	if sourceURL != "" && !doc.IsRemoteURL(imgSrc) {
		if resolved, _, err := doc.ResolveRelativeURL(sourceURL, imgSrc); err == nil {
			imgSrc = resolved
		}
	}
	ent := cache.Get(baseDir, imgSrc)
	maxW := gtx.Constraints.Max.X
	radius := gtx.Dp(6)

	if ent == nil || ent.loading {
		h := gtx.Dp(48)
		fillRRect(gtx.Ops, image.Rect(0, 0, maxW, h), radius, th.BgSubtle)
		off := op.Offset(image.Pt(gtx.Dp(12), gtx.Dp(14))).Push(gtx.Ops)
		layoutSingleLineLabel(gtx, fonts, fonts.Mono(font.Normal, font.Regular), unit.Sp(12), th.FgMuted, "Loading image: "+blk.ImageSrc)
		off.Pop()
		return layout.Dimensions{Size: image.Pt(maxW, h)}
	}

	if ent.err != nil || ent.size.X <= 0 || ent.size.Y <= 0 {
		h := gtx.Dp(44)
		fillRRect(gtx.Ops, image.Rect(0, 0, maxW, h), radius, th.BgSubtle)
		strokeRRect(gtx.Ops, image.Rect(0, 0, maxW, h), radius, 1, th.Border)
		lbl := fmt.Sprintf("[Image: %s — %s]", blk.ImageAlt, blk.ImageSrc)
		if blk.ImageAlt == "" {
			lbl = fmt.Sprintf("[Image: %s]", blk.ImageSrc)
		}
		off := op.Offset(image.Pt(gtx.Dp(12), gtx.Dp(12))).Push(gtx.Ops)
		layoutSingleLineLabel(gtx, fonts, fonts.Mono(font.Normal, font.Regular), unit.Sp(12), th.FgMuted, lbl)
		off.Pop()
		return layout.Dimensions{Size: image.Pt(maxW, h)}
	}

	scale := float32(1.0)
	if ent.size.X > maxW {
		scale = float32(maxW) / float32(ent.size.X)
	}
	maxH := gtx.Dp(520)
	if int(float32(ent.size.Y)*scale) > maxH {
		scale = float32(maxH) / float32(ent.size.Y)
	}
	drawW := max(1, int(float32(ent.size.X)*scale))
	drawH := max(1, int(float32(ent.size.Y)*scale))

	xOff := (maxW - drawW) / 2
	if xOff < 0 {
		xOff = 0
	}

	imgOp := ent.op
	if ent.anim != nil {
		var nextAt time.Time
		imgOp, nextAt = ent.anim.frameAt(gtx.Now)
		if !nextAt.IsZero() {
			gtx.Execute(op.InvalidateCmd{At: nextAt})
		}
	}

	stack := op.Offset(image.Pt(xOff, 0)).Push(gtx.Ops)
	cl := clip.UniformRRect(image.Rect(0, 0, drawW, drawH), radius).Push(gtx.Ops)
	aff := op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(scale, scale))).Push(gtx.Ops)
	imgOp.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	aff.Pop()
	cl.Pop()
	strokeRRect(gtx.Ops, image.Rect(0, 0, drawW, drawH), radius, 1, config.WithAlpha(th.Border, 160))
	stack.Pop()

	totalH := drawH
	if blk.ImageAlt != "" {
		capOff := op.Offset(image.Pt(0, drawH+gtx.Dp(6))).Push(gtx.Ops)
		cd := layoutSingleLineLabel(gtx, fonts, fonts.Body(font.Normal, font.Italic), unit.Sp(12), th.FgMuted, blk.ImageAlt)
		capOff.Pop()
		totalH += gtx.Dp(6) + cd.Size.Y
	}
	return layout.Dimensions{Size: image.Pt(maxW, totalH)}
}
