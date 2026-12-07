package term

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Image is one decoded inline picture. Source keeps the pixels; the UI turns
// them into a bitmap and draws the placement's source rectangle.
type Image struct {
	ID            uint32
	ProtocolID    uint32
	Width, Height int
	Cols, Rows    int
	Source        image.Image
	Bytes         int
	Kitty         bool
	Version       uint64
	// Pending is true while a large payload decodes off the parser thread.
	// The placement exists and reserves its cells, but Source is nil until
	// PumpImages applies the pixels.
	Pending bool

	// Frames animates GIFs and multi-frame kitty images. Source is the first
	// frame; frameAt is only touched by the UI thread.
	Frames     []image.Image
	Delays     []time.Duration
	Animating  bool
	frameIndex int
	frameAt    time.Time
}

// HasAnimation reports whether this image has more than one frame.
func (img *Image) HasAnimation() bool {
	return img != nil && img.Animating && len(img.Frames) > 1
}

// FrameAt returns the frame visible at now, advancing on the image's own
// timeline. It is safe to call every UI frame.
func (img *Image) FrameAt(now time.Time) image.Image {
	if img == nil || len(img.Frames) < 2 {
		if img == nil {
			return nil
		}
		return img.Source
	}
	if !img.Animating {
		return img.Frames[img.frameIndex%len(img.Frames)]
	}
	if img.frameAt.IsZero() || now.Before(img.frameAt) {
		img.frameAt = now
	}
	elapsed := now.Sub(img.frameAt)
	for i, d := range img.Delays {
		if d <= 0 {
			d = 80 * time.Millisecond
		}
		if elapsed < d {
			img.frameIndex = i % len(img.Frames)
			return img.Frames[img.frameIndex]
		}
		elapsed -= d
	}
	// Drop the completed cycle from the timeline so long-running animations
	// do not accumulate unbounded time.
	img.frameAt = now.Add(-elapsed)
	img.frameIndex = 0
	return img.Frames[0]
}

// FrameNumber is FrameAt's index, used as part of the bitmap cache key.
func (img *Image) FrameNumber(now time.Time) int {
	if img == nil || len(img.Frames) < 2 {
		return 0
	}
	src := img.FrameAt(now)
	for i, f := range img.Frames {
		if f == src {
			return i
		}
	}
	return 0
}

// ImagePlacement anchors one image to a retained line. LineID survives
// scrolling and reflow, so the picture moves with the text it was printed
// beside instead of staying at a fixed screen row.
type ImagePlacement struct {
	ID                uint32
	ImageID           uint32
	LineID            uint64
	Column            int
	WidthCells        int
	HeightCells       int
	WidthPixels       int
	HeightPixels      int
	Source            image.Rectangle
	ProtocolPlacement uint32
	Z                 int32
}

const (
	maxImages          = 64
	maxImagePlacements = 256
	maxImagePixels     = 4 << 20
	maxImageBytes      = 64 << 20
	maxImageDimension  = 4096
)

func (e *Emulator) nextImageID() uint32 {
	e.nextImage++
	if e.nextImage == 0 {
		e.nextImage = 1
	}
	return e.nextImage
}

func (e *Emulator) nextPlacementID() uint32 {
	e.nextPlacement++
	if e.nextPlacement == 0 {
		e.nextPlacement = 1
	}
	return e.nextPlacement
}

func imageBytes(src image.Image) int {
	if src == nil {
		return 0
	}
	b := src.Bounds()
	return b.Dx() * b.Dy() * 4
}

func validImageSize(w, h int) bool {
	return w > 0 && h > 0 && w <= maxImageDimension && h <= maxImageDimension && w*h <= maxImagePixels
}

// storeImage keeps one decoded image and evicts the oldest pictures when the
// count or byte budget is exceeded. The budget is total decoded RGBA bytes,
// not the compressed payload, so a few large screenshots cannot pin the app.
func (e *Emulator) reserveImage(id uint32, w, h int) *Image {
	if id == 0 {
		return nil
	}
	if e.images == nil {
		e.images = make(map[uint32]*Image)
	}
	if old := e.images[id]; old != nil {
		e.dropImage(id)
	}
	img := &Image{ID: id, Width: w, Height: h, Cols: 1, Rows: 1, Kitty: true, Pending: true}
	e.images[id] = img
	e.imageOrder = append(e.imageOrder, id)
	for len(e.imageOrder) > maxImages {
		e.dropImage(e.imageOrder[0])
	}
	return img
}

func (e *Emulator) storeImage(id uint32, src image.Image, cols, rows int) *Image {
	return e.storeImageAt(id, src, cols, rows, true)
}

func (e *Emulator) storeImageAt(id uint32, src image.Image, cols, rows int, display bool) *Image {
	if src == nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if !validImageSize(w, h) {
		return nil
	}
	if id == 0 {
		id = e.nextImageID()
	}
	if e.images == nil {
		e.images = make(map[uint32]*Image)
	}
	if old := e.images[id]; old != nil {
		e.dropImage(id)
	}
	if cols <= 0 && rows <= 0 {
		cw, ch := e.cellPixelsW, e.cellPixelsH
		if cw < 1 {
			cw = 8
		}
		if ch < 1 {
			ch = 16
		}
		cols = (w + cw - 1) / cw
		rows = (h + ch - 1) / ch
	}
	cols, rows = fitAspect(cols, rows, w, h, e.cellPixelsW, e.cellPixelsH)
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	if cols > 2000 {
		cols = 2000
	}
	if rows > 2000 {
		rows = 2000
	}
	img := &Image{ID: id, Width: w, Height: h, Cols: cols, Rows: rows, Source: src, Bytes: imageBytes(src), Version: 1}
	e.images[id] = img
	e.imageOrder = append(e.imageOrder, id)
	e.imageBytes += img.Bytes
	for len(e.imageOrder) > maxImages || e.imageBytes > maxImageBytes {
		if len(e.imageOrder) == 0 {
			break
		}
		old := e.imageOrder[0]
		e.imageOrder = e.imageOrder[1:]
		e.dropImage(old)
	}
	if display {
		e.placeImage(img, cols, rows, 0, 0, w, h, 0, 0)
	}
	return img
}

const asyncImageBytes = 256 << 10

type imageJob struct {
	id     uint32
	raw    []byte
	format int
	sixel  *sixelImage
}

type imageResult struct {
	id     uint32
	src    image.Image
	frames []image.Image
	delays []time.Duration
	err    error
}

// decodeImageData decodes a still, or every frame of a GIF. Kitty animation
// frames arrive through a=f and are appended separately.
func decodeImageData(raw []byte) (image.Image, []image.Image, []time.Duration, error) {
	if len(raw) >= 6 && (string(raw[:6]) == "GIF87a" || string(raw[:6]) == "GIF89a") {
		g, err := gif.DecodeAll(bytes.NewReader(raw))
		if err == nil && len(g.Image) > 0 {
			frames, delays := composeGIF(g)
			return frames[0], frames, delays, nil
		}
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	return src, nil, nil, err
}

func composeGIF(g *gif.GIF) ([]image.Image, []time.Duration) {
	if g == nil || len(g.Image) == 0 {
		return nil, nil
	}
	bounds := g.Image[0].Bounds()
	canvas := image.NewNRGBA(bounds)
	frames := make([]image.Image, 0, len(g.Image))
	delays := make([]time.Duration, 0, len(g.Image))
	for i, frame := range g.Image {
		if i > 0 && i-1 < len(g.Disposal) && g.Disposal[i-1] == gif.DisposalBackground {
			prev := g.Image[i-1].Bounds()
			draw.Draw(canvas, prev, image.Transparent, image.Point{}, draw.Src)
		}
		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
		copyFrame := image.NewNRGBA(bounds)
		copy(copyFrame.Pix, canvas.Pix)
		frames = append(frames, copyFrame)
		d := 10 * time.Millisecond
		if i < len(g.Delay) && g.Delay[i] > 0 {
			d = time.Duration(g.Delay[i]) * 10 * time.Millisecond
		}
		delays = append(delays, d)
	}
	return frames, delays
}

func framesBytes(frames []image.Image) int {
	total := 0
	for _, f := range frames {
		total += imageBytes(f)
	}
	return total
}

// queueImageDecode starts the one decoder goroutine the terminal needs and
// hands it a payload. Keeping it per emulator means a closed tab's decoder
// exits with the tab.
func (e *Emulator) queueImageDecode(job imageJob) {
	e.imageOnce.Do(func() {
		e.imageJobs = make(chan imageJob, 4)
		e.imageResults = make(chan imageResult, 4)
		go func() {
			for job := range e.imageJobs {
				var src image.Image
				var frames []image.Image
				var delays []time.Duration
				var err error
				if job.sixel != nil {
					src = job.sixel.raster()
				} else {
					switch job.format {
					case 0, 100:
						src, frames, delays, err = decodeImageData(job.raw)
					}
				}
				e.imageResults <- imageResult{id: job.id, src: src, frames: frames, delays: delays, err: err}
			}
		}()
	})
	e.imagePending.Add(1)
	select {
	case e.imageJobs <- job:
	default:
		// The queue is bounded; decode inline rather than drop the picture.
		e.imagePending.Add(-1)
		e.decodeImageInline(job)
	}
}

func (e *Emulator) decodeImageInline(job imageJob) {
	if job.sixel != nil {
		e.applyImageResult(imageResult{id: job.id, src: job.sixel.raster()})
		return
	}
	src, frames, delays, err := decodeImageData(job.raw)
	e.applyImageResult(imageResult{id: job.id, src: src, frames: frames, delays: delays, err: err})
}

// PumpImages applies finished decodes. The UI calls it at the start of a
// frame; it returns true when a picture became drawable.
func (e *Emulator) PumpImages() bool {
	if e == nil || e.imageResults == nil {
		return false
	}
	applied := false
	for {
		select {
		case r := <-e.imageResults:
			e.imagePending.Add(-1)
			if e.applyImageResult(r) {
				applied = true
			}
		default:
			return applied
		}
	}
}

// PendingImages reports whether a decode is still in flight, so the UI can
// keep asking for frames until the picture appears.
func (e *Emulator) PendingImages() bool {
	return e != nil && e.imagePending.Load() > 0
}

// HasAnimations reports whether any retained image needs periodic frames.
func (e *Emulator) HasAnimations() bool {
	if e == nil {
		return false
	}
	for _, img := range e.images {
		if img.HasAnimation() {
			return true
		}
	}
	return false
}

func (e *Emulator) applyImageResult(r imageResult) bool {
	img := e.images[r.id]
	if img == nil || !img.Pending {
		return false
	}
	if r.err != nil || r.src == nil {
		e.dropImage(r.id)
		return true
	}
	b := r.src.Bounds()
	img.Width, img.Height = b.Dx(), b.Dy()
	img.Source = r.src
	img.Frames = r.frames
	img.Delays = r.delays
	if len(r.frames) > 1 {
		img.Animating = true
	}
	img.frameIndex = 0
	img.frameAt = time.Time{}
	img.Bytes = imageBytes(r.src)
	if len(r.frames) > 1 {
		img.Bytes = framesBytes(r.frames)
	}
	img.Pending = false
	img.Version++
	e.imageBytes += img.Bytes
	for len(e.imageOrder) > maxImages || e.imageBytes > maxImageBytes {
		if len(e.imageOrder) == 0 {
			break
		}
		e.dropImage(e.imageOrder[0])
	}
	return true
}

// Image returns a decoded inline image by id.
func (e *Emulator) Image(id uint32) *Image {
	if e == nil {
		return nil
	}
	return e.images[id]
}

// appendFrame adds one a=f frame. The first frame of a new image is already
// in Source; later frames only extend the timeline.
func (e *Emulator) appendFrame(img *Image, src image.Image, delay time.Duration) {
	if e == nil || img == nil || src == nil {
		return
	}
	if len(img.Frames) == 0 {
		img.Frames = []image.Image{img.Source}
		img.Delays = []time.Duration{delay}
	}
	old := img.Bytes
	img.Frames = append(img.Frames, src)
	img.Delays = append(img.Delays, delay)
	img.Animating = true
	img.frameAt = time.Time{}
	img.Version++
	img.Bytes = framesBytes(img.Frames)
	e.imageBytes += img.Bytes - old
	for e.imageBytes > maxImageBytes && len(e.imageOrder) > 1 {
		e.dropImage(e.imageOrder[0])
	}
}

// attachFrames turns a still image into an animation without re-reserving its
// placement. The first frame becomes Source so non-animating paths keep
// working unchanged.
func (e *Emulator) attachFrames(img *Image, frames []image.Image, delays []time.Duration) {
	if e == nil || img == nil || len(frames) < 2 {
		return
	}
	old := img.Bytes
	img.Frames = frames
	img.Delays = delays
	img.Source = frames[0]
	img.Animating = true
	img.frameIndex = 0
	img.frameAt = time.Time{}
	img.Bytes = framesBytes(frames)
	img.Version++
	e.imageBytes += img.Bytes - old
	for e.imageBytes > maxImageBytes && len(e.imageOrder) > 1 {
		e.dropImage(e.imageOrder[0])
	}
}

// Placements returns a stable, z-ordered copy of the current image placements.
func (e *Emulator) Placements() []ImagePlacement {
	if e == nil || len(e.placements) == 0 {
		return nil
	}
	out := make([]ImagePlacement, 0, len(e.placements))
	for _, id := range e.placementOrder {
		if p := e.placements[id]; p != nil {
			out = append(out, *p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Z < out[j].Z })
	return out
}

// ImageRow returns the absolute buffer row of a retained line. Line 0 is the
// oldest history row, matching the coordinates the renderer already uses.
func (e *Emulator) ImageRow(lineID uint64) (int, bool) {
	if e == nil || lineID == 0 {
		return 0, false
	}
	if e.scr == e.alt {
		for row, id := range e.alt.ids {
			if id == lineID {
				return row, true
			}
		}
		return 0, false
	}
	if e.main != nil && e.main.sb != nil {
		for i := 0; i < e.main.sb.len(); i++ {
			if e.main.sb.idAt(i) == lineID {
				return i, true
			}
		}
	}
	if e.main != nil {
		for row, id := range e.main.ids {
			if id == lineID {
				return e.main.sb.len() + row, true
			}
		}
	}
	return 0, false
}

// HasLine reports whether a retained line identity still exists.
func (e *Emulator) HasLine(lineID uint64) bool {
	_, ok := e.ImageRow(lineID)
	return ok
}

func (e *Emulator) placeImage(img *Image, cols, rows, sx, sy, sw, sh int, z int32, protocolPlacement uint32) {
	e.placeImageMove(img, cols, rows, sx, sy, sw, sh, z, protocolPlacement, true)
}

// placeImageMove places an image and optionally advances the cursor below it.
// DECSDM (?80h) keeps the cursor at the image origin, so SIXEL passes false.
func (e *Emulator) placeImageMove(img *Image, cols, rows, sx, sy, sw, sh int, z int32, protocolPlacement uint32, move bool) {
	if e == nil || e.scr == nil || img == nil {
		return
	}
	s := e.scr
	x0, y0 := s.cur.X, s.cur.Y
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x0 >= s.w || y0 >= s.h {
		return
	}
	if cols < 1 {
		cw := e.cellPixelsW
		if cw < 1 {
			cw = 8
		}
		cols = (max(sw, 1) + cw - 1) / cw
	}
	if rows < 1 {
		ch := e.cellPixelsH
		if ch < 1 {
			ch = 16
		}
		rows = (max(sh, 1) + ch - 1) / ch
	}
	cols, rows = fitAspect(cols, rows, sw, sh, e.cellPixelsW, e.cellPixelsH)
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	cols = min(cols, s.w-x0)
	rows = min(rows, s.h-y0)
	if cols < 1 || rows < 1 {
		return
	}
	if sx < 0 {
		sx = 0
	}
	if sy < 0 {
		sy = 0
	}
	if sx >= img.Width {
		sx = img.Width - 1
	}
	if sy >= img.Height {
		sy = img.Height - 1
	}
	if sw <= 0 {
		sw = img.Width - sx
	}
	if sh <= 0 {
		sh = img.Height - sy
	}
	sw = min(sw, img.Width-sx)
	sh = min(sh, img.Height-sy)
	if sw < 1 || sh < 1 {
		return
	}

	// Erase whatever occupied the cells: text under an image is not visible,
	// and a new placement replaces the old picture in the same rectangle.
	if e.placements == nil {
		e.placements = make(map[uint32]*ImagePlacement)
	}
	for y := y0; y < y0+rows; y++ {
		e.dropPlacementsInRow(s.ids[y], x0, x0+cols)
	}
	b := s.blank()
	for y := y0; y < y0+rows; y++ {
		for x := x0; x < x0+cols; x++ {
			s.lines[y][x] = b
		}
		s.wrapped[y] = false
	}

	id := e.nextPlacementID()
	p := &ImagePlacement{
		ID: id, ImageID: img.ID, LineID: s.ids[y0], Column: x0,
		WidthCells: cols, HeightCells: rows, WidthPixels: sw, HeightPixels: sh,
		Source: image.Rect(sx, sy, sx+sw, sy+sh), ProtocolPlacement: protocolPlacement, Z: z,
	}
	e.placements[id] = p
	e.placementOrder = append(e.placementOrder, id)
	for len(e.placementOrder) > maxImagePlacements {
		e.dropPlacement(e.placementOrder[0])
	}

	// Keep the legacy anchor cell populated for tests, hit testing and older
	// owners that read cells rather than the placement list.
	c := &s.lines[y0][x0]
	c.Content = " "
	c.Width = 1
	c.Image = img.ID
	c.Placement = id
	c.ImageCols = cols
	c.ImageRows = rows
	c.ImageX = 0
	c.ImageY = 0
	img.Cols, img.Rows = cols, rows
	if move {
		s.cur.X = x0
		s.cur.Y = min(y0+rows, s.h-1)
	} else {
		s.cur.X = x0
		s.cur.Y = y0
	}
	s.cur.pendingWrap = false
	s.lastX, s.lastY = -1, -1
}

func (e *Emulator) dropPlacement(id uint32) {
	if e == nil || id == 0 || e.placements == nil {
		return
	}
	if _, ok := e.placements[id]; !ok {
		return
	}
	delete(e.placements, id)
	for i, candidate := range e.placementOrder {
		if candidate == id {
			e.placementOrder = append(e.placementOrder[:i], e.placementOrder[i+1:]...)
			break
		}
	}
	e.clearPlacementCells(id)
}

func (e *Emulator) clearPlacementCells(id uint32) {
	clear := func(lines [][]Cell, ids []uint64) {
		for y := range lines {
			for x := range lines[y] {
				if lines[y][x].Placement == id {
					lines[y][x] = EmptyCell
				}
			}
		}
	}
	if e.main != nil {
		clear(e.main.lines, e.main.ids)
	}
	if e.alt != nil {
		clear(e.alt.lines, e.alt.ids)
	}
	if e.main != nil && e.main.sb != nil {
		for i := 0; i < e.main.sb.len(); i++ {
			line := e.main.sb.line(i)
			for x := range line {
				if line[x].Placement == id {
					line[x] = EmptyCell
				}
			}
		}
	}
}

func (e *Emulator) dropPlacementsOnLine(lineID uint64) {
	if e == nil || lineID == 0 || len(e.placements) == 0 {
		return
	}
	for id, p := range e.placements {
		if p.LineID == lineID {
			e.dropPlacement(id)
		}
	}
}

func (e *Emulator) dropPlacementsInRow(lineID uint64, from, to int) {
	if e == nil || lineID == 0 || len(e.placements) == 0 {
		return
	}
	target, ok := e.ImageRow(lineID)
	if !ok {
		return
	}
	for id, p := range e.placements {
		anchor, ok := e.ImageRow(p.LineID)
		if !ok || target < anchor || target >= anchor+max(p.HeightCells, 1) {
			continue
		}
		if p.Column < to && p.Column+p.WidthCells > from {
			e.dropPlacement(id)
		}
	}
}

func (e *Emulator) dropImage(id uint32) {
	if e == nil || id == 0 {
		return
	}
	for pid, p := range e.placements {
		if p.ImageID == id {
			e.dropPlacement(pid)
		}
	}
	if img := e.images[id]; img != nil {
		if img.ProtocolID != 0 {
			e.dropVirtualImage(img.ProtocolID)
		}
		e.imageBytes -= img.Bytes
		delete(e.images, id)
	}
	for i, candidate := range e.imageOrder {
		if candidate == id {
			e.imageOrder = append(e.imageOrder[:i], e.imageOrder[i+1:]...)
			break
		}
	}
}

func (e *Emulator) clearImages() {
	for id := range e.placements {
		e.dropPlacement(id)
	}
	e.images = nil
	e.imageOrder = nil
	e.placements = nil
	e.placementOrder = nil
	e.virtuals = nil
	e.imageBytes = 0
	e.kittyPending = nil
}

// PruneImages drops placements whose line was evicted from history or whose
// image was evicted by the byte budget.
func (e *Emulator) PruneImages() {
	if e == nil || len(e.placements) == 0 {
		return
	}
	for id, p := range e.placements {
		if e.images[p.ImageID] == nil || !e.HasLine(p.LineID) {
			e.dropPlacement(id)
		}
	}
}

// handleString dispatches a completed DCS or APC string to the image decoders.
func (e *Emulator) handleString(kind byte, payload []byte) {
	switch kind {
	case '_': // APC: Kitty graphics
		if len(payload) > 0 && payload[0] == 'G' {
			e.handleKitty(payload[1:])
		}
	case 'P': // DCS: SIXEL
		if i := bytes.IndexByte(payload, 'q'); i >= 0 {
			ok := true
			for _, b := range payload[:i] {
				if (b < '0' || b > '9') && b != ';' {
					ok = false
					break
				}
			}
			if ok {
				e.handleSixel(payload[i+1:])
			}
		}
	}
}

type kittyChunk struct {
	data []byte
	meta string
}

type kittyParams struct {
	action       byte
	medium       byte
	compression  byte
	format       int
	width        int
	height       int
	imageID      uint32
	placementID  uint32
	columns      int
	rows         int
	sourceX      int
	sourceY      int
	sourceWidth  int
	sourceHeight int
	z            int32
	more         bool
	quiet        int
	delete       byte
	unicode      bool
	dataSize     int
	dataOffset   int
}

func parseKittyFields(meta string) kittyParams {
	p := kittyParams{action: 't', medium: 'd', format: 32}
	for _, part := range strings.Split(meta, ",") {
		k, v, ok := strings.Cut(part, "=")
		if !ok || len(k) != 1 {
			continue
		}
		n := atoi(v)
		switch k[0] {
		case 'a':
			if len(v) == 1 {
				p.action = v[0]
			}
		case 't':
			if len(v) == 1 {
				p.medium = v[0]
			}
		case 'o':
			if len(v) == 1 {
				p.compression = v[0]
			}
		case 'f':
			p.format = n
		case 's':
			p.width = n
		case 'v':
			p.height = n
		case 'i':
			p.imageID = uint32(n)
		case 'p':
			p.placementID = uint32(n)
		case 'c':
			p.columns = n
		case 'r':
			p.rows = n
		case 'X':
			p.sourceX = n
		case 'Y':
			p.sourceY = n
		case 'w':
			p.sourceWidth = n
		case 'h':
			p.sourceHeight = n
		case 'z':
			p.z = int32(n)
		case 'm':
			p.more = n == 1
		case 'q':
			p.quiet = n
		case 'd':
			if len(v) == 1 {
				p.delete = v[0]
			}
		case 'U':
			p.unicode = n == 1
		case 'S':
			p.dataSize = n
		case 'O':
			p.dataOffset = n
		}
	}
	return p
}

func (e *Emulator) handleKitty(payload []byte) {
	meta, data, _ := bytes.Cut(payload, []byte(";"))
	params := parseKittyFields(string(meta))
	key := fmt.Sprintf("%d:%d", params.imageID, params.placementID)
	if e.kittyPending == nil {
		e.kittyPending = map[string]kittyChunk{}
	}
	chunk := e.kittyPending[key]
	if params.more || len(chunk.data) > 0 {
		chunk.data = append(chunk.data, data...)
		if len(chunk.data) > maxImageBytes {
			delete(e.kittyPending, key)
			e.kittyReply(params, "EFBIG:image payload exceeds limit")
			return
		}
		if params.more {
			if chunk.meta == "" {
				chunk.meta = string(meta)
			}
			e.kittyPending[key] = chunk
			return
		}
		data = chunk.data
		delete(e.kittyPending, key)
	}

	switch params.action {
	case 'q':
		id := params.imageID
		if id == 0 {
			id = e.nextImageID()
		}
		e.kittyReplyID(params, id, "OK")
		return
	case 'd':
		e.deleteKitty(params)
		e.kittyReply(params, "OK")
		return
	case 'p':
		img := e.findKittyImage(params.imageID)
		if img == nil {
			e.kittyReply(params, "ENOENT:image not found")
			return
		}
		if params.unicode {
			e.addVirtualPlacement(img, params.columns, params.rows, params.placementID)
			e.kittyReply(params, "OK")
			return
		}
		e.placeImage(img, params.columns, params.rows, params.sourceX, params.sourceY,
			params.sourceWidth, params.sourceHeight, params.z, params.placementID)
		e.kittyReply(params, "OK")
		return
	case 'a':
		img := e.findKittyImage(params.imageID)
		if img == nil {
			e.kittyReply(params, "ENOENT:image not found")
			return
		}
		// For a=a, s is the animation state (1 stop, 2 run, 3 run once) and
		// c is the current frame; the generic field parser puts them in width
		// and columns.
		if params.width == 1 {
			img.Animating = false
		} else if params.width >= 2 {
			img.Animating = true
			img.frameAt = time.Time{}
		}
		if params.columns >= 0 && params.columns < len(img.Frames) {
			img.frameIndex = params.columns
		}
		e.kittyReply(params, "OK")
		return
	}

	if params.medium != 0 && params.medium != 'd' {
		if !e.local {
			e.kittyReply(params, "EINVAL:file media is only accepted for local terminals")
			return
		}
		raw, err := e.readKittyMedia(params, data)
		if err != nil {
			e.kittyReply(params, "EINVAL:"+err.Error())
			return
		}
		data = []byte(base64.StdEncoding.EncodeToString(raw))
	}
	raw, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		e.kittyReply(params, "EINVAL:invalid base64")
		return
	}
	if params.compression == 'z' {
		zr, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			e.kittyReply(params, "EINVAL:invalid compressed payload")
			return
		}
		raw, err = io.ReadAll(io.LimitReader(zr, maxImageBytes+1))
		zr.Close()
		if err != nil || len(raw) > maxImageBytes {
			e.kittyReply(params, "EINVAL:invalid compressed payload")
			return
		}
	} else if params.compression != 0 {
		e.kittyReply(params, "EINVAL:unsupported compression")
		return
	}

	// Large stills decode off the parser thread. Reserve the cells now so
	// the cursor and scrollback anchors stay exactly where the program
	// printed them; the pixels arrive on the next PumpImages.
	if (params.action == 'T' || params.action == 't') && (params.format == 0 || params.format == 100) && len(raw) > asyncImageBytes {
		cfg, _, cfgErr := image.DecodeConfig(bytes.NewReader(raw))
		if cfgErr == nil && validImageSize(cfg.Width, cfg.Height) {
			id := params.imageID
			if id == 0 {
				id = e.nextImageID()
			}
			img := e.reserveImage(id, cfg.Width, cfg.Height)
			if img != nil {
				img.ProtocolID, img.Kitty = params.imageID, true
				if img.ProtocolID == 0 {
					img.ProtocolID = id
				}
				if params.unicode {
					e.addVirtualPlacement(img, params.columns, params.rows, params.placementID)
				} else if params.action == 'T' {
					e.placeImage(img, params.columns, params.rows, params.sourceX, params.sourceY,
						params.sourceWidth, params.sourceHeight, params.z, params.placementID)
				}
				e.queueImageDecode(imageJob{id: id, raw: append([]byte(nil), raw...), format: params.format})
				e.kittyReplyID(params, id, "OK")
				return
			}
		}
	}
	var src image.Image
	var frames []image.Image
	var delays []time.Duration
	switch params.format {
	case 0, 100:
		src, frames, delays, err = decodeImageData(raw)
	case 24, 32:
		src, err = rawKitty(raw, params.format == 32, params.width, params.height)
	default:
		e.kittyReply(params, "EINVAL:unsupported format")
		return
	}
	if err != nil || src == nil {
		e.kittyReply(params, "EINVAL:invalid image data")
		return
	}
	if params.action == 'f' {
		delay := time.Duration(params.z) * time.Millisecond
		if delay <= 0 {
			delay = 100 * time.Millisecond
		}
		img := e.findKittyImage(params.imageID)
		if img == nil {
			id := params.imageID
			if id == 0 {
				id = e.nextImageID()
			}
			img = e.storeImageAt(id, src, 0, 0, false)
			if img == nil {
				e.kittyReply(params, "ENOMEM:image limits exceeded")
				return
			}
			img.ProtocolID, img.Kitty = id, true
			img.Frames = []image.Image{src}
			img.Delays = []time.Duration{delay}
			img.Bytes = framesBytes(img.Frames)
			e.kittyReply(params, "OK")
			return
		}
		e.appendFrame(img, src, delay)
		e.kittyReply(params, "OK")
		return
	}
	id := params.imageID
	if id == 0 {
		id = e.nextImageID()
	}
	img := e.storeImageAt(id, src, params.columns, params.rows, false)
	if img == nil {
		e.kittyReply(params, "ENOMEM:image limits exceeded")
		return
	}
	protocolID := params.imageID
	if protocolID == 0 {
		protocolID = id
	}
	img.ProtocolID, img.Kitty = protocolID, true
	e.attachFrames(img, frames, delays)
	if params.unicode {
		e.addVirtualPlacement(img, params.columns, params.rows, params.placementID)
	} else if params.action == 'T' {
		e.placeImage(img, params.columns, params.rows, params.sourceX, params.sourceY,
			params.sourceWidth, params.sourceHeight, params.z, params.placementID)
	}
	e.kittyReplyID(params, id, "OK")
}

// readKittyMedia reads t=f (file), t=t (temporary file) and t=s (shared
// memory) payloads. The path is base64 in the payload. Shared memory is read
// through the small platform adapter in shm_*.go.
func (e *Emulator) readKittyMedia(params kittyParams, data []byte) ([]byte, error) {
	if params.medium != 'f' && params.medium != 't' && params.medium != 's' {
		return nil, fmt.Errorf("unsupported media type")
	}
	rawPath, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		return nil, fmt.Errorf("invalid media path")
	}
	path := string(rawPath)
	if path == "" || strings.ContainsRune(path, 0) {
		return nil, fmt.Errorf("invalid media path")
	}
	if params.medium == 's' {
		return readSharedMemory(path, params.dataSize, params.dataOffset)
	}
	if !filepath.IsAbs(path) {
		if path, err = filepath.Abs(path); err != nil {
			return nil, fmt.Errorf("invalid media path")
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read media file")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if err != nil || len(raw) > maxImageBytes {
		return nil, fmt.Errorf("media file is too large")
	}
	if params.medium == 't' {
		_ = os.Remove(path)
	}
	return raw, nil
}

func (e *Emulator) kittyReply(params kittyParams, status string) {
	e.kittyReplyID(params, params.imageID, status)
}

func (e *Emulator) kittyReplyID(params kittyParams, id uint32, status string) {
	if params.quiet == 2 || (params.quiet == 1 && status == "OK") {
		return
	}
	if id == 0 {
		id = e.nextImageID()
	}
	reply := fmt.Sprintf("\x1b_Gi=%d", id)
	if params.placementID != 0 {
		reply += fmt.Sprintf(",p=%d", params.placementID)
	}
	reply += ";" + status + "\x1b\\"
	e.reply(reply)
}

func (e *Emulator) findKittyImage(id uint32) *Image {
	if id == 0 {
		return nil
	}
	for _, img := range e.images {
		if img.Kitty && img.ProtocolID == id {
			return img
		}
	}
	return nil
}

func (e *Emulator) deleteKitty(params kittyParams) {
	switch params.delete {
	case 'i', 0, 'a':
		for pid, p := range e.placements {
			img := e.images[p.ImageID]
			if img != nil && img.Kitty && (params.delete == 'a' || params.delete == 0 || img.ProtocolID == params.imageID) {
				e.dropPlacement(pid)
			}
		}
		if params.delete == 'a' || params.delete == 0 {
			for id, img := range e.images {
				if img.Kitty {
					e.dropImage(id)
				}
			}
		}
	case 'I':
		e.dropImageByProtocol(params.imageID)
	case 'p':
		if params.placementID != 0 {
			for pid, p := range e.placements {
				if p.ProtocolPlacement == params.placementID {
					e.dropPlacement(pid)
				}
			}
		}
	case 'P':
		for pid, p := range e.placements {
			if p.ProtocolPlacement == params.placementID {
				e.dropImage(p.ImageID)
				e.dropPlacement(pid)
			}
		}
	case 'A':
		for id, img := range e.images {
			if img.Kitty {
				e.dropImage(id)
			}
		}
	}
}

func (e *Emulator) dropImageByProtocol(id uint32) {
	for iid, img := range e.images {
		if img.Kitty && img.ProtocolID == id {
			e.dropImage(iid)
			return
		}
	}
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func rawKitty(data []byte, alpha bool, w, h int) (image.Image, error) {
	bpp := 3
	if alpha {
		bpp = 4
	}
	if !validImageSize(w, h) || len(data) < w*h*bpp {
		return nil, fmt.Errorf("bad raw kitty image")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, j := 0, 0; i < w*h; i, j = i+1, j+bpp {
		a := uint8(255)
		if alpha {
			a = data[j+3]
		}
		img.Pix[i*4] = data[j]
		img.Pix[i*4+1] = data[j+1]
		img.Pix[i*4+2] = data[j+2]
		img.Pix[i*4+3] = a
	}
	return img, nil
}

type itermDimension struct {
	value int
	unit  byte // 'c' cells, 'p' pixels, '%' percent, 0 auto
}

// handleITerm2 handles OSC 1337;File=...:base64.
func (e *Emulator) handleITerm2(payload string) {
	if strings.HasPrefix(payload, "File=") {
		payload = payload[len("File="):]
	}
	args, data, ok := strings.Cut(payload, ":")
	if !ok {
		return
	}
	fields := map[string]string{}
	for _, part := range strings.Split(args, ";") {
		if k, v, ok := strings.Cut(part, "="); ok {
			fields[k] = v
		}
	}
	if fields["inline"] == "0" {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return
	}
	if size := atoi(fields["size"]); size > 0 && size != len(raw) {
		return
	}
	width := parseItermDimension(fields["width"])
	height := parseItermDimension(fields["height"])
	if len(raw) > asyncImageBytes {
		if cfg, _, cfgErr := image.DecodeConfig(bytes.NewReader(raw)); cfgErr == nil && validImageSize(cfg.Width, cfg.Height) {
			cols, rows := itermPlacement(width, height, fields["preserveAspectRatio"] != "0", cfg.Width, cfg.Height, e.cellPixelsW, e.cellPixelsH, e.scr.w)
			img := e.reserveImage(e.nextImageID(), cfg.Width, cfg.Height)
			if img != nil {
				e.placeImage(img, cols, rows, 0, 0, cfg.Width, cfg.Height, 0, 0)
				e.queueImageDecode(imageJob{id: img.ID, raw: append([]byte(nil), raw...), format: 0})
			}
			return
		}
	}
	src, frames, delays, err := decodeImageData(raw)
	if err != nil {
		return
	}
	cols, rows := itermPlacement(width, height, fields["preserveAspectRatio"] != "0", src.Bounds().Dx(), src.Bounds().Dy(), e.cellPixelsW, e.cellPixelsH, e.scr.w)
	img := e.storeImageAt(0, src, cols, rows, false)
	if img == nil {
		return
	}
	e.attachFrames(img, frames, delays)
	e.placeImage(img, cols, rows, 0, 0, img.Width, img.Height, 0, 0)
}

func parseItermDimension(v string) itermDimension {
	if v == "" || v == "auto" {
		return itermDimension{}
	}
	if strings.HasSuffix(v, "%") {
		n := atoi(strings.TrimSuffix(v, "%"))
		return itermDimension{value: n, unit: '%'}
	}
	if strings.HasSuffix(v, "px") {
		n := atoi(strings.TrimSuffix(v, "px"))
		if n > 0 {
			return itermDimension{value: n, unit: 'p'}
		}
		return itermDimension{}
	}
	n := atoi(v)
	if n > 0 {
		return itermDimension{value: n, unit: 'c'}
	}
	return itermDimension{}
}

// itermPlacement converts iTerm2 width/height fields into cells and pixels,
// including percent-of-screen and preserve-aspect-ratio behavior.
func itermPlacement(width, height itermDimension, preserve bool, pixelWidth, pixelHeight, cellW, cellH, screenCols int) (int, int) {
	if cellW < 1 {
		cellW = 8
	}
	if cellH < 1 {
		cellH = 16
	}
	toCols := func(d itermDimension) int {
		switch d.unit {
		case 'c':
			return d.value
		case 'p':
			return (d.value + cellW - 1) / cellW
		case '%':
			return max(screenCols*d.value/100, 1)
		}
		return 0
	}
	cols, rows := toCols(width), toCols(height)
	if preserve {
		switch {
		case cols > 0 && rows == 0:
			rows = max((cols*cellW*pixelHeight+pixelWidth/2)/pixelWidth/cellH, 1)
		case rows > 0 && cols == 0:
			cols = max((rows*cellH*pixelWidth+pixelHeight/2)/pixelHeight/cellW, 1)
		}
	}
	return cols, rows
}

func fitAspect(cols, rows, w, h, cw, ch int) (int, int) {
	if cw < 1 {
		cw = 8
	}
	if ch < 1 {
		ch = 16
	}
	if cols > 0 && rows == 0 && w > 0 && h > 0 {
		rows = max((cols*cw*h+w/2)/w/ch, 1)
	} else if rows > 0 && cols == 0 && w > 0 && h > 0 {
		cols = max((rows*ch*w+h/2)/h/cw, 1)
	}
	return cols, rows
}

type sixelPoint struct {
	x, y int
	c    color.NRGBA
}

// sixelImage is the parsed point list before it becomes a bitmap. Parsing is
// cheap enough for the parser thread; rasterizing a large image is not, so the
// point list is handed to the image worker instead.
type sixelImage struct {
	w, h   int
	points []sixelPoint
}

// handleSixel decodes SIXEL: raster attributes, RGB and HLS colour registers,
// repeats, carriage return and sixel bands. The decoder paints into a sparse
// point list first so malformed or oversized streams cannot allocate a huge
// bitmap before the dimensions are known.
func decodeSixel(data []byte) *sixelImage {
	palette := [256]color.NRGBA{}
	defaults := [...][3]uint8{
		{0, 0, 0}, {0, 0, 255}, {255, 0, 0}, {0, 255, 0},
		{255, 0, 255}, {0, 255, 255}, {255, 255, 0}, {255, 255, 255},
		{51, 51, 51}, {51, 51, 255}, {255, 51, 51}, {51, 255, 51},
		{255, 51, 255}, {51, 255, 255}, {255, 255, 51}, {204, 204, 204},
	}
	for i, c := range defaults {
		palette[i] = color.NRGBA{R: c[0], G: c[1], B: c[2], A: 255}
	}
	cur := 0
	x, y := 0, 0
	maxX, maxY := 0, 0
	var points []sixelPoint
	set := func(px, py int, c color.NRGBA) {
		if px < 0 || py < 0 || px >= maxImageDimension || py >= maxImageDimension || len(points) >= maxImagePixels {
			return
		}
		points = append(points, sixelPoint{px, py, c})
		if px+1 > maxX {
			maxX = px + 1
		}
		if py+1 > maxY {
			maxY = py + 1
		}
	}
	for i := 0; i < len(data); i++ {
		b := data[i]
		switch {
		case b == '"':
			j := i + 1
			parts := []int{}
			start := j
			for j <= len(data) {
				if j == len(data) || data[j] == ';' || data[j] == '#' || data[j] == '$' || data[j] == '-' || (data[j] >= '?' && data[j] <= '~') {
					if j > start {
						parts = append(parts, atoi(string(data[start:j])))
					}
					if j == len(data) || data[j] != ';' {
						break
					}
					j++
					start = j
					continue
				}
				j++
			}
			if len(parts) >= 4 {
				if parts[2] > 0 && parts[2] <= maxImageDimension {
					maxX = max(maxX, parts[2])
				}
				if parts[3] > 0 && parts[3] <= maxImageDimension {
					maxY = max(maxY, parts[3])
				}
			}
			i = j - 1
		case b == '#':
			j := i + 1
			for j < len(data) && data[j] >= '0' && data[j] <= '9' {
				j++
			}
			reg := atoi(string(data[i+1 : j]))
			cur = reg & 255
			if j < len(data) && data[j] == ';' {
				params := []int{}
				j++
				start := j
				for j <= len(data) {
					if j == len(data) || data[j] == ';' || data[j] == '#' || data[j] == '$' || data[j] == '-' || (data[j] >= '?' && data[j] <= '~') {
						if j > start {
							params = append(params, atoi(string(data[start:j])))
						}
						if j == len(data) || data[j] != ';' {
							break
						}
						j++
						start = j
						continue
					}
					j++
				}
				if len(params) >= 4 && params[0] == 2 {
					palette[cur] = color.NRGBA{R: pct(params[1]), G: pct(params[2]), B: pct(params[3]), A: 255}
				} else if len(params) >= 4 && params[0] == 1 {
					r, g, bl := hlsToRGB(params[1], params[2], params[3])
					palette[cur] = color.NRGBA{R: r, G: g, B: bl, A: 255}
				}
			}
			i = j - 1
		case b == '!':
			j := i + 1
			for j < len(data) && data[j] >= '0' && data[j] <= '9' {
				j++
			}
			n := max(atoi(string(data[i+1:j])), 1)
			if j < len(data) && data[j] >= '?' && data[j] <= '~' {
				for k := 0; k < n; k++ {
					sixelChar(data[j], x, y, palette[cur], set)
					x++
				}
				i = j
			}
		case b == '$':
			x = 0
		case b == '-':
			x = 0
			y += 6
		case b >= '?' && b <= '~':
			sixelChar(b, x, y, palette[cur], set)
			x++
		}
	}
	if maxX == 0 || maxY == 0 || len(points) == 0 {
		return nil
	}
	return &sixelImage{w: maxX, h: maxY, points: points}
}

func (s *sixelImage) raster() image.Image {
	if s == nil || s.w <= 0 || s.h <= 0 {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, s.w, s.h))
	for _, pt := range s.points {
		img.SetNRGBA(pt.x, pt.y, pt.c)
	}
	return img
}

// handleSixel parses the payload on the parser thread, reserves the placement,
// and rasterizes large pictures on the image worker. DECSDM (?80h) keeps the
// cursor at the image origin; the modern default advances below the image.
func (e *Emulator) handleSixel(data []byte) {
	parsed := decodeSixel(data)
	if parsed == nil {
		return
	}
	move := !e.m.sixelScroll
	if len(parsed.points) >= 32<<10 {
		id := e.nextImageID()
		img := e.reserveImage(id, parsed.w, parsed.h)
		if img != nil {
			img.Kitty = false
			e.placeImageMove(img, 0, 0, 0, 0, parsed.w, parsed.h, 0, 0, move)
			e.queueImageDecode(imageJob{id: id, sixel: parsed})
			return
		}
	}
	src := parsed.raster()
	img := e.storeImageAt(0, src, 0, 0, false)
	if img == nil {
		return
	}
	e.placeImageMove(img, 0, 0, 0, 0, parsed.w, parsed.h, 0, 0, move)
}

func pct(v int) uint8 {
	return uint8(min(max(v, 0), 100) * 255 / 100)
}

// hlsToRGB converts SIXEL's HLS (hue 0..360, lightness/saturation 0..100).
func hlsToRGB(h, l, s int) (uint8, uint8, uint8) {
	h = ((h % 360) + 360) % 360
	l = min(max(l, 0), 100)
	s = min(max(s, 0), 100)
	lf, sf := float64(l)/100, float64(s)/100
	c := (1 - math.Abs(2*lf-1)) * sf
	hp := float64(h) / 60
	x := c * (1 - math.Abs(math.Mod(hp, 2)-1))
	var r, g, b float64
	switch {
	case hp < 1:
		r, g, b = c, x, 0
	case hp < 2:
		r, g, b = x, c, 0
	case hp < 3:
		r, g, b = 0, c, x
	case hp < 4:
		r, g, b = 0, x, c
	case hp < 5:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	m := lf - c/2
	to := func(v float64) uint8 { return uint8(min(max((v+m)*255, 0), 255)) }
	return to(r), to(g), to(b)
}

func sixelChar(b byte, x, y int, c color.NRGBA, set func(int, int, color.NRGBA)) {
	bits := b - '?'
	for bit := 0; bit < 6; bit++ {
		if bits&(1<<bit) != 0 {
			set(x, y+bit, c)
		}
	}
}
