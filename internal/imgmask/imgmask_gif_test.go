package imgmask

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"runtime"
	"strings"
	"testing"
)

func encodeGIF(t *testing.T, g *gif.GIF) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// An animated GIF is refused before its frames are decoded: each frame
// is as large as the GIF, a few KB of LZW each, so decoding them all to
// count them held gigabytes for an image of a few MB (40 frames of 1000×1000
// here: 40 MB, where one frame is 1 MB).
func TestAnimatedGIFRefusedUndecoded(t *testing.T) {
	frame := image.NewPaletted(image.Rect(0, 0, 1000, 1000), color.Palette{color.White, color.Black})
	g := &gif.GIF{}
	for range 40 {
		g.Image, g.Delay = append(g.Image, frame), append(g.Delay, 10)
	}
	data := base64.StdEncoding.EncodeToString(encodeGIF(t, g))
	if len(data) > 1<<20 {
		t.Fatalf("the GIF is %d bytes: the case is a small file", len(data))
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := decode(data)
	runtime.ReadMemStats(&after)
	if err == nil || !strings.Contains(err.Error(), "animated") {
		t.Fatalf("decode: %v", err)
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > 8<<20 {
		t.Errorf("refusing it allocated %d MB: its frames were decoded", n>>20)
	}
}

// gifFrames reads a GIF's blocks as Go's encoder writes them: a global and
// a local palette, a graphic control extension and a loop count's
// application extension.
func TestGIFFrames(t *testing.T) {
	bw := color.Palette{color.White, color.Black}
	rb := color.Palette{color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}}
	one := func(p color.Palette) *image.Paletted { return image.NewPaletted(image.Rect(0, 0, 8, 8), p) }
	still := encodeGIF(t, &gif.GIF{Image: []*image.Paletted{one(bw)}, Delay: []int{10}, LoopCount: 2})
	two := encodeGIF(t, &gif.GIF{Image: []*image.Paletted{one(bw), one(rb)}, Delay: []int{10, 10}, LoopCount: 2})
	noLoop := encodeGIF(t, &gif.GIF{Image: []*image.Paletted{one(bw), one(rb)}, Delay: []int{10, 10}, LoopCount: -1})
	var plain bytes.Buffer
	if err := gif.Encode(&plain, one(bw), nil); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		b    []byte
		want int
	}{
		"one frame":                {still, 1},
		"gif.Encode":               {plain.Bytes(), 1},
		"two frames":               {two, 2},
		"two, no loop count":       {noLoop, 2},
		"one frame, no trailer":    {still[:len(still)-1], 1},
		"cut in its frame":         {still[:len(still)-6], 0},
		"cut in its header":        {still[:9], 0},
		"an unknown block":         {append(still[:len(still)-1:len(still)-1], 0x99), 0},
		"two frames, cut after it": {two[:len(two)-1], 2},
	} {
		if got := gifFrames(c.b); got != c.want {
			t.Errorf("%s: %d frames, want %d", name, got, c.want)
		}
	}
	if _, err := decode(base64.StdEncoding.EncodeToString(still)); err != nil {
		t.Errorf("a still GIF: %v", err)
	}
}

func TestGIFCanvasBackground(t *testing.T) {
	red, white, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 255, 255}
	global := color.Palette{red, white, blue, color.Black}
	canvas := image.Rect(0, 0, 60, 60)
	frame := canvas.Inset(10)
	local := make(color.Palette, 256)
	for i := range local {
		local[i] = color.RGBA{0, 0, uint8(i), 255}
	}
	for _, tc := range []struct {
		name       string
		rect       image.Rectangle
		palette    color.Palette
		background byte
		corner     color.RGBA
	}{
		{"nonzero", frame, global, 1, white},
		{"transparent background", frame, color.Palette{red, color.Transparent, blue, color.Black}, 1, color.RGBA{}},
		{"transparent other index", frame, color.Palette{color.Transparent, white, blue, color.Black}, 1, white},
		{"local transparent background", frame, color.Palette{blue, color.Transparent}, 1, color.RGBA{}},
		{"local transparent other index", frame, color.Palette{color.Transparent, blue}, 1, white},
		{"zero", frame, global, 0, red},
		{"local reordered", frame, color.Palette{white, blue}, 1, white},
		{"local missing white", frame, color.Palette{blue, red}, 1, white},
		{"local with unused slots", frame, local, 1, white},
		{"invalid index", frame, global, 4, red},
		{"full frame", canvas, global, 1, blue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := image.NewPaletted(tc.rect, tc.palette)
			index := uint8(tc.palette.Index(blue))
			for i := range p.Pix {
				p.Pix[i] = index
			}
			data := encodeGIF(t, &gif.GIF{
				Config: image.Config{ColorModel: global, Width: canvas.Dx(), Height: canvas.Dy()},
				Image:  []*image.Paletted{p}, Delay: []int{0}, BackgroundIndex: tc.background,
			})
			img, err := decode(base64.StdEncoding.EncodeToString(data))
			if err != nil {
				t.Fatal(err)
			}
			_, out, err := cover(img, []image.Rectangle{canvas.Inset(25)})
			if err != nil {
				t.Fatal(err)
			}
			got, err := gif.Decode(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds() != canvas {
				t.Fatalf("bounds %v, want %v", got.Bounds(), canvas)
			}
			for point, want := range map[image.Point]color.RGBA{
				{0, 0}: tc.corner, {59, 59}: tc.corner, {15, 15}: blue, {30, 30}: {0, 0, 0, 255},
			} {
				if c := got.At(point.X, point.Y); c != want {
					t.Errorf("pixel %v = %v, want %v", point, c, want)
				}
			}
		})
	}
}

func TestGIFBackgroundFullPalette(t *testing.T) {
	// Transparent is closer to black than any opaque entry.
	p := make(color.Palette, 256)
	p[0] = color.Transparent
	for i := 1; i < len(p); i++ {
		p[i] = color.RGBA{255, 255, uint8(i), 255}
	}
	frame := image.NewPaletted(image.Rect(1, 1, 17, 17), p)
	for i := range frame.Pix {
		frame.Pix[i] = byte(i)
	}
	canvas := image.NewPaletted(image.Rect(0, 0, 18, 18), p)
	if got := gifBackground(canvas, frame, color.Black); got != 1 {
		t.Errorf("background index = %d, want nearest opaque index 1", got)
	}
}
