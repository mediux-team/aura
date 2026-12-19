package artwork

import (
	"aura/models"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/gen2brain/gav1d/avif"
	resvg "github.com/kanrichan/resvg-go"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/webp"
)

func toPNG(ctx context.Context, data []byte, contentType string, file models.ImageFile) (out []byte, err error) {
	// A malformed asset must fail only its own download, including in collections.
	defer func() {
		if r := recover(); r != nil {
			out = nil
			err = fmt.Errorf("image decoder: %v", r)
		}
	}()
	if contentType == "image/svg+xml" {
		return renderSVG(ctx, data, file)
	}
	var config func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	switch contentType {
	case "image/webp":
		config, decode = webp.DecodeConfig, webp.Decode
	case "image/avif":
		config, decode = avif.DecodeConfig, func(r io.Reader) (image.Image, error) { return avif.Decode(r) }
	case "image/gif":
		config, decode = gif.DecodeConfig, gif.Decode // First frame only.
	default:
		return nil, fmt.Errorf("unsupported image format %q", contentType)
	}
	size, err := config(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if err := checkSize(size.Width, size.Height); err != nil {
		return nil, err
	}
	img, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	// A GIF's first frame may occupy only part of its logical screen.
	if contentType == "image/gif" && img.Bounds() != image.Rect(0, 0, size.Width, size.Height) {
		img = gifCanvas(img, size)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gifCanvas(frame image.Image, size image.Config) image.Image {
	canvas := image.NewNRGBA(image.Rect(0, 0, size.Width, size.Height))
	draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Src)
	return canvas
}

func checkSize(w, h int) error {
	if w <= 0 || h <= 0 || w > 64_000_000/h {
		return fmt.Errorf("invalid or oversized image (%d x %d)", w, h)
	}
	return nil
}

// The embedded renderer has no system fonts. A named but unavailable
// font would otherwise cause the entire text element to disappear.
var svgFontFamily = regexp.MustCompile(`(?i)\bfont-family\s*=\s*("[^"]*"|'[^']*')`)

func renderSVG(ctx context.Context, data []byte, file models.ImageFile) ([]byte, error) {
	w, h, err := svgSize(data, file)
	if err != nil {
		return nil, err
	}
	if err := checkSize(w, h); err != nil {
		return nil, err
	}
	runtime, err := resvg.NewContext(ctx)
	if err != nil {
		return nil, err
	}
	defer runtime.Close()
	renderer, err := runtime.NewRenderer()
	if err != nil {
		return nil, err
	}
	defer renderer.Close()
	if err := renderer.LoadFontData(goregular.TTF); err != nil {
		return nil, err
	}
	if err := renderer.LoadFontData(gobold.TTF); err != nil {
		return nil, err
	}
	data = svgFontFamily.ReplaceAll(data, []byte(`font-family="Go"`))
	if err := renderer.SetFontFamily("Go"); err != nil {
		return nil, err
	}
	return renderer.RenderWithSize(data, uint32(w), uint32(h))
}

// Use MediUX's pixel dimensions first, then intrinsic dimensions or the viewBox.
// Only self-contained artwork goes to the renderer.
func svgSize(data []byte, file models.ImageFile) (int, int, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var width, height, vw, vh float64
	root := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, 0, err
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if !root && start.Name.Local != "svg" {
			return 0, 0, fmt.Errorf("expected an SVG document")
		}
		for _, attr := range start.Attr {
			v := strings.TrimSpace(attr.Value)
			if attr.Name.Local == "href" && !strings.HasPrefix(v, "#") && !strings.HasPrefix(v, "data:image/png;base64,") && !strings.HasPrefix(v, "data:image/jpeg;base64,") {
				return 0, 0, fmt.Errorf("external SVG reference")
			}
			if root {
				continue
			}
			switch attr.Name.Local {
			case "width":
				width, _ = strconv.ParseFloat(strings.TrimSuffix(v, "px"), 64)
			case "height":
				height, _ = strconv.ParseFloat(strings.TrimSuffix(v, "px"), 64)
			case "viewBox":
				parts := strings.Fields(strings.ReplaceAll(v, ",", " "))
				if len(parts) == 4 {
					vw, _ = strconv.ParseFloat(parts[2], 64)
					vh, _ = strconv.ParseFloat(parts[3], 64)
				}
			}
		}
		root = true
	}
	if !root {
		return 0, 0, fmt.Errorf("empty SVG")
	}
	if file.Width > 0 && file.Height > 0 {
		return file.Width, file.Height, nil
	}
	if width <= 0 || height <= 0 {
		width, height = vw, vh
	}
	if width <= 0 || height <= 0 {
		return 0, 0, fmt.Errorf("missing SVG dimensions")
	}
	if file.Width > 0 {
		height *= float64(file.Width) / width
		width = float64(file.Width)
	}
	if file.Height > 0 {
		width *= float64(file.Height) / height
		height = float64(file.Height)
	}
	return int(width + 0.5), int(height + 0.5), nil
}
