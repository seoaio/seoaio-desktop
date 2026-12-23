// Icons fetches the small logo of every place of the catalog once, makes it a 64 by 64 PNG and
// keeps it with the interface, so that the app shows the logos without going online.
//
//	go run ./scripts/icons            only the places that have no logo yet
//	go run ./scripts/icons -all       every place again
//
// It reads the start page of each place with one GET, takes the largest icon the page names,
// or /favicon.ico, and draws it again: nothing of the downloaded file is kept but its pixels.
// The logos belong to their owners; the app shows them only to name the places.
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/sync/errgroup"

	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/guard"
)

const (
	side     = 64
	dir      = "frontend/src/directories/icons"
	maxPage  = 2 << 20
	maxImage = 1 << 20
)

func main() {
	all := flag.Bool("all", false, "fetch every logo again")
	flag.Parse()
	if err := run(*all); err != nil {
		fmt.Fprintln(os.Stderr, "icons:", err)
		os.Exit(1)
	}
}

func run(all bool) error {
	list, err := directory.Builtin()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: a folder of the source tree.
		return err
	}
	client := guard.NewClient(guard.Options{Timeout: 20 * time.Second})
	var made, missed atomic.Int64
	g, ctx := errgroup.WithContext(context.Background())
	g.SetLimit(12)
	for _, d := range list {
		path := filepath.Join(dir, d.ID+".png")
		if _, err := os.Stat(path); err == nil && !all {
			continue
		}
		g.Go(func() error {
			img, err := fetch(ctx, client, d)
			if err != nil {
				missed.Add(1)
				fmt.Printf("- %s: %v\n", d.ID, err)
				return nil
			}
			var b bytes.Buffer
			if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, img); err != nil {
				return err
			}
			made.Add(1)
			return os.WriteFile(path, b.Bytes(), 0o644) //nolint:gosec // G306: a picture of the source tree, public anyway.
		})
	}
	err = g.Wait()
	fmt.Printf("%d logos made, %d places without one\n", made.Load(), missed.Load())
	return err
}

// fetch finds the logo of one place.
func fetch(ctx context.Context, c *http.Client, d directory.Directory) (image.Image, error) {
	pages := []string{}
	for _, raw := range []string{d.Home, d.URL} {
		if u, err := guard.ParseURL(raw); err == nil {
			for _, p := range []string{u.Scheme + "://" + u.Host + "/", raw} {
				if !slices.Contains(pages, p) {
					pages = append(pages, p)
				}
			}
		}
	}
	last := errors.New("no address")
	for _, page := range pages {
		icons, base, err := links(ctx, c, page)
		if err != nil {
			last = err
			continue
		}
		icons = append(icons, icon{href: base.ResolveReference(&url.URL{Path: "/favicon.ico"}).String()})
		for _, i := range icons {
			img, err := picture(ctx, c, i.href)
			if err == nil {
				return backed(square(img)), nil
			}
			last = err
		}
	}
	return nil, last
}

type icon struct {
	href string
	size int
}

// links reads the icons a page names, the largest first.
func links(ctx context.Context, c *http.Client, page string) ([]icon, *url.URL, error) {
	body, base, err := get(ctx, c, page, maxPage, "text/html")
	if err != nil {
		return nil, nil, err
	}
	var out []icon
	z := html.NewTokenizer(bytes.NewReader(body))
	for {
		switch z.Next() {
		case html.ErrorToken:
			slices.SortStableFunc(out, func(a, b icon) int { return b.size - a.size })
			return out, base, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := z.TagName()
			if string(name) != "link" || !more {
				continue
			}
			attrs := map[string]string{}
			for more {
				var k, v []byte
				k, v, more = z.TagAttr()
				attrs[string(k)] = strings.TrimSpace(string(v))
			}
			rel := strings.Fields(strings.ToLower(attrs["rel"]))
			kind := strings.ToLower(attrs["type"])
			href, err := base.Parse(attrs["href"])
			if attrs["href"] == "" || err != nil || (href.Scheme != "http" && href.Scheme != "https") ||
				strings.Contains(kind, "svg") || strings.HasSuffix(strings.ToLower(href.Path), ".svg") || strings.Contains(kind, "webp") {
				continue
			}
			var size int
			switch {
			case slices.Contains(rel, "apple-touch-icon") || slices.Contains(rel, "apple-touch-icon-precomposed"):
				size = 180
			case slices.Contains(rel, "icon"):
				size = 32
			default:
				continue
			}
			if s := attrs["sizes"]; s != "" {
				if w, _, ok := strings.Cut(strings.Fields(s)[0], "x"); ok {
					if n, err := strconv.Atoi(w); err == nil {
						size = n
					}
				}
			}
			out = append(out, icon{href: href.String(), size: size})
		}
	}
}

func get(ctx context.Context, c *http.Client, address string, limit int64, want string) ([]byte, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, err
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("%s answered %d", address, res.StatusCode)
	}
	if want != "" && !strings.Contains(res.Header.Get("Content-Type"), want) {
		return nil, nil, fmt.Errorf("%s is no %s", address, want)
	}
	body, err := guard.ReadLimited(res.Body, limit)
	return body, res.Request.URL, err
}

// picture downloads and decodes one icon.
func picture(ctx context.Context, c *http.Client, address string) (image.Image, error) {
	body, _, err := get(ctx, c, address, maxImage, "")
	if err != nil {
		return nil, err
	}
	var img image.Image
	switch {
	case bytes.HasPrefix(body, []byte("\x89PNG")):
		img, err = png.Decode(bytes.NewReader(body))
	case bytes.HasPrefix(body, []byte("\xff\xd8")):
		img, err = jpeg.Decode(bytes.NewReader(body))
	case bytes.HasPrefix(body, []byte("GIF8")):
		img, err = gif.Decode(bytes.NewReader(body))
	case bytes.HasPrefix(body, []byte{0, 0, 1, 0}):
		img, err = ico(body)
	default:
		return nil, fmt.Errorf("%s is no picture we read", address)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", address, err)
	}
	b := img.Bounds()
	if b.Dx() < 16 || b.Dy() < 16 || b.Dx() > 4096 || b.Dy() > 4096 {
		return nil, fmt.Errorf("%s is %dx%d", address, b.Dx(), b.Dy())
	}
	if blank(img) {
		return nil, fmt.Errorf("%s is empty", address)
	}
	return img, nil
}

// ico reads the largest picture of an icon file: a PNG, or a bitmap of 1 to 32 bits.
func ico(b []byte) (image.Image, error) {
	if len(b) < 6 {
		return nil, errors.New("short icon")
	}
	count := int(binary.LittleEndian.Uint16(b[4:]))
	best, bestSize, bestBits := -1, 0, 0
	for i := range count {
		e := 6 + 16*i
		if e+16 > len(b) {
			break
		}
		w := int(b[e])
		if w == 0 {
			w = 256
		}
		bits := int(binary.LittleEndian.Uint16(b[e+6:]))
		if w > bestSize || w == bestSize && bits > bestBits {
			best, bestSize, bestBits = e, w, bits
		}
	}
	if best < 0 {
		return nil, errors.New("icon without pictures")
	}
	size, offset := int(binary.LittleEndian.Uint32(b[best+8:])), int(binary.LittleEndian.Uint32(b[best+12:]))
	if offset < 0 || size <= 0 || offset+size > len(b) || offset+size < offset {
		return nil, errors.New("icon out of bounds")
	}
	data := b[offset : offset+size]
	if bytes.HasPrefix(data, []byte("\x89PNG")) {
		return png.Decode(bytes.NewReader(data))
	}
	return bitmap(data)
}

// bitmap reads the picture of an icon file that is no PNG: a header, colors, the rows from
// the bottom up, and a mask that says which pixels are clear.
func bitmap(d []byte) (image.Image, error) {
	if len(d) < 40 {
		return nil, errors.New("short bitmap")
	}
	head := int(binary.LittleEndian.Uint32(d))
	// The header holds signed numbers; the check below turns away all but small ones.
	w, h := int(int32(binary.LittleEndian.Uint32(d[4:]))), int(int32(binary.LittleEndian.Uint32(d[8:])))/2 //nolint:gosec // G115: see above.
	bits, compression := int(binary.LittleEndian.Uint16(d[14:])), binary.LittleEndian.Uint32(d[16:])
	used := int(binary.LittleEndian.Uint32(d[32:]))
	if w <= 0 || h <= 0 || w > 256 || h > 256 || compression != 0 || head < 40 || head > len(d) {
		return nil, errors.New("bitmap we do not read")
	}
	var palette []color.NRGBA
	at := head
	if bits <= 8 {
		n := used
		if n == 0 {
			n = 1 << bits
		}
		if at+4*n > len(d) {
			return nil, errors.New("short palette")
		}
		for i := range n {
			p := d[at+4*i:]
			palette = append(palette, color.NRGBA{R: p[2], G: p[1], B: p[0], A: 255})
		}
		at += 4 * n
	}
	switch bits {
	case 1, 4, 8, 24, 32:
	default:
		return nil, fmt.Errorf("bitmap of %d bits", bits)
	}
	stride := (w*bits + 31) / 32 * 4
	mask := (w + 31) / 32 * 4
	if at+stride*h > len(d) {
		return nil, errors.New("short bitmap rows")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	alpha := false
	for y := range h {
		row := d[at+(h-1-y)*stride:]
		for x := range w {
			var c color.NRGBA
			switch bits {
			case 32:
				p := row[4*x:]
				c = color.NRGBA{R: p[2], G: p[1], B: p[0], A: p[3]}
				alpha = alpha || p[3] != 0
			case 24:
				p := row[3*x:]
				c = color.NRGBA{R: p[2], G: p[1], B: p[0], A: 255}
			default:
				per := 8 / bits
				i := int(row[x/per]>>(8-bits*(x%per+1))) & (1<<bits - 1)
				if i >= len(palette) {
					return nil, errors.New("color out of the palette")
				}
				c = palette[i]
			}
			img.SetNRGBA(x, y, c)
		}
	}
	// The mask counts when the colors carry no transparency of their own.
	if m := at + stride*h; !alpha && m+mask*h <= len(d) {
		for y := range h {
			row := d[m+(h-1-y)*mask:]
			for x := range w {
				if row[x/8]>>(7-x%8)&1 == 1 {
					img.SetNRGBA(x, y, color.NRGBA{})
				}
			}
		}
	}
	return img, nil
}

// blank reports a picture without anything to see.
func blank(img image.Image) bool {
	b := img.Bounds()
	first := color.NRGBAModel.Convert(img.At(b.Min.X, b.Min.Y)).(color.NRGBA)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A != 0 && c != first {
				return false
			}
		}
	}
	return true
}

// backed puts a light logo on a dark square: the app shows logos on white.
func backed(img *image.NRGBA) *image.NRGBA {
	var light, seen, clear float64
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+4]
		if p[3] < 128 {
			clear++
			continue
		}
		seen++
		light += (0.2126*float64(p[0]) + 0.7152*float64(p[1]) + 0.0722*float64(p[2])) / 255
	}
	if seen == 0 || clear/(seen+clear) < 0.25 || light/seen < 0.82 {
		return img
	}
	out := image.NewNRGBA(img.Rect)
	draw.Draw(out, out.Rect, &image.Uniform{C: color.NRGBA{R: 24, G: 24, B: 27, A: 255}}, image.Point{}, draw.Src)
	draw.Draw(out, out.Rect, img, image.Point{}, draw.Over)
	return out
}

// square draws the picture in the middle of a clear square of side pixels: small ones with
// whole pixels, so they stay sharp, large ones by averaging.
func square(img image.Image) *image.NRGBA {
	b := img.Bounds()
	src := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	w, h := b.Dx(), b.Dy()
	long := max(w, h)
	out := image.NewNRGBA(image.Rect(0, 0, side, side))
	if long <= side/2 {
		k := side / long
		ox, oy := (side-w*k)/2, (side-h*k)/2
		for y := range h * k {
			for x := range w * k {
				out.SetNRGBA(ox+x, oy+y, src.NRGBAAt(x/k, y/k))
			}
		}
		return out
	}
	tw, th := w*side/long, h*side/long
	ox, oy := (side-tw)/2, (side-th)/2
	for ty := range th {
		for tx := range tw {
			x0, x1 := tx*w/tw, max((tx+1)*w/tw, tx*w/tw+1)
			y0, y1 := ty*h/th, max((ty+1)*h/th, ty*h/th+1)
			var r, g, bl, a, n float64
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					c := src.NRGBAAt(x, y)
					f := float64(c.A) / 255
					r, g, bl, a, n = r+float64(c.R)*f, g+float64(c.G)*f, bl+float64(c.B)*f, a+f, n+1
				}
			}
			if a == 0 {
				continue
			}
			out.SetNRGBA(ox+tx, oy+ty, color.NRGBA{R: uint8(r/a + 0.5), G: uint8(g/a + 0.5), B: uint8(bl/a + 0.5), A: uint8(a/n*255 + 0.5)})
		}
	}
	return out
}
