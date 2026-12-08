package ui

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
	_ "golang.org/x/image/webp"
)

type cachedImage struct {
	op      paint.ImageOp
	size    image.Point
	err     error
	loading bool
}

// ImageCache decodes local PNG/JPEG/GIF/WebP files asynchronously so Frame 1 never blocks.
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
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		return &cachedImage{err: fmt.Errorf("remote image (%s)", src)}
	}
	full := src
	if !filepath.IsAbs(full) && baseDir != "" {
		full = filepath.Join(baseDir, src)
	}
	full = filepath.Clean(full)

	c.mu.RLock()
	if ent, ok := c.entries[full]; ok {
		c.mu.RUnlock()
		return ent
	}
	c.mu.RUnlock()

	c.mu.Lock()
	if ent, ok := c.entries[full]; ok {
		c.mu.Unlock()
		return ent
	}
	ent := &cachedImage{loading: true}
	c.entries[full] = ent
	c.mu.Unlock()

	go func() {
		f, err := os.Open(full)
		if err != nil {
			c.finish(full, nil, err)
			return
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		if err != nil {
			c.finish(full, nil, err)
			return
		}
		c.finish(full, img, nil)
	}()

	return ent
}

func (c *ImageCache) finish(path string, img image.Image, err error) {
	c.mu.Lock()
	if err != nil {
		c.entries[path] = &cachedImage{err: err}
	} else {
		iop := paint.NewImageOp(img)
		c.entries[path] = &cachedImage{
			op:   iop,
			size: img.Bounds().Size(),
		}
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
	blk doc.Block,
) layout.Dimensions {
	ent := cache.Get(baseDir, blk.ImageSrc)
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

	stack := op.Offset(image.Pt(xOff, 0)).Push(gtx.Ops)
	cl := clip.UniformRRect(image.Rect(0, 0, drawW, drawH), radius).Push(gtx.Ops)
	aff := op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(scale, scale))).Push(gtx.Ops)
	ent.op.Add(gtx.Ops)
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
