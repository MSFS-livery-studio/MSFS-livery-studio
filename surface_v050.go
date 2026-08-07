//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const textureCount = 15

var textureOutputNames = [textureCount]string{
	"A380X_FUSE1.png",
	"A380X_FUSE2.png",
	"A380X_FUSE3.png",
	"A380X_FUSE4.png",
	"A380X_FUSE5.png",
	"A380_EXTERIOR_WING1.png",
	"A380_EXTERIOR_WING1_2.png",
	"A380_EXTERIOR_WING2.png",
	"A380_EXTERIOR_WING2_2.png",
	"A380_EXTERIOR_ENG_LH.png",
	"A380_EXTERIOR_ENG_RH.png",
	"A380_EXTERTIOR_PYLON.png",
	"A380_EXTERIOR_WINGFENCE.png",
	"A380X_ACCESSORIES.png",
	"A380_COCKPIT_WINDSHIELD_FRAME_4k.png",
}

type PreviewTri struct {
	V      [3][3]float32
	Region uint8
	SX, SY uint16
}

func loadEmbeddedA380XSurfaceAssets(profileZip []byte) (map[string]*image.Alpha, map[string]*image.RGBA, [textureCount]*image.RGBA, []PreviewTri, error) {
	masks := make(map[string]*image.Alpha)
	guides := make(map[string]*image.RGBA)
	var bakeMaps [textureCount]*image.RGBA
	var preview []PreviewTri

	zr, err := zip.NewReader(bytes.NewReader(profileZip), int64(len(profileZip)))
	if err != nil {
		return masks, guides, bakeMaps, preview, err
	}
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		r, openErr := f.Open()
		if openErr != nil {
			return masks, guides, bakeMaps, preview, openErr
		}
		data, readErr := io.ReadAll(r)
		r.Close()
		if readErr != nil {
			return masks, guides, bakeMaps, preview, readErr
		}
		switch {
		case strings.HasPrefix(name, "A380X/surface_masks/") && strings.HasSuffix(name, ".png"):
			im, _, e := image.Decode(bytes.NewReader(data))
			if e != nil {
				return masks, guides, bakeMaps, preview, e
			}
			kind := strings.TrimSuffix(filepath.Base(name), ".png")
			if im.Bounds().Dx() != canvasW || im.Bounds().Dy() != canvasH {
				im = resizeNearest(toRGBA(im), canvasW, canvasH)
			}
			masks[kind] = imageToAlpha(im)
		case strings.HasPrefix(name, "A380X/surface_guides/") && strings.HasSuffix(name, ".png"):
			im, _, e := image.Decode(bytes.NewReader(data))
			if e != nil {
				return masks, guides, bakeMaps, preview, e
			}
			kind := strings.TrimSuffix(filepath.Base(name), ".png")
			if im.Bounds().Dx() != canvasW || im.Bounds().Dy() != canvasH {
				im = resizeNearest(toRGBA(im), canvasW, canvasH)
			}
			guides[kind] = toRGBA(im)
		case strings.HasPrefix(name, "A380X/bake_maps/") && strings.HasSuffix(name, ".png"):
			base := strings.TrimSuffix(filepath.Base(name), ".png")
			var idx int
			if _, e := fmt.Sscanf(base, "%d", &idx); e == nil && idx >= 0 && idx < textureCount {
				im, _, de := image.Decode(bytes.NewReader(data))
				if de != nil {
					return masks, guides, bakeMaps, preview, de
				}
				bakeMaps[idx] = toRGBA(im)
			}
		case name == "A380X/preview_mesh.bin":
			tris, e := decodePreviewMesh(data)
			if e != nil {
				return masks, guides, bakeMaps, preview, e
			}
			preview = tris
		}
	}
	if len(masks) != partCount || len(guides) != partCount {
		return masks, guides, bakeMaps, preview, fmt.Errorf("surface profile contains %d masks and %d guides", len(masks), len(guides))
	}
	if len(preview) == 0 {
		return masks, guides, bakeMaps, preview, fmt.Errorf("3D preview mesh is missing")
	}
	return masks, guides, bakeMaps, preview, nil
}

func decodePreviewMesh(data []byte) ([]PreviewTri, error) {
	if len(data) < 12 || string(data[:8]) != "MLSMESH1" {
		return nil, fmt.Errorf("invalid preview mesh")
	}
	count := int(binary.LittleEndian.Uint32(data[8:12]))
	const rec = 41 // 9 float32 + uint8 + 2 uint16
	if count < 1 || len(data) < 12+count*rec {
		return nil, fmt.Errorf("preview mesh is truncated")
	}
	out := make([]PreviewTri, count)
	off := 12
	for i := 0; i < count; i++ {
		for v := 0; v < 3; v++ {
			for c := 0; c < 3; c++ {
				bits := binary.LittleEndian.Uint32(data[off : off+4])
				off += 4
				out[i].V[v][c] = math.Float32frombits(bits)
			}
		}
		out[i].Region = data[off]
		off++
		out[i].SX = binary.LittleEndian.Uint16(data[off : off+2])
		off += 2
		out[i].SY = binary.LittleEndian.Uint16(data[off : off+2])
		off += 2
	}
	return out, nil
}

func bakeSurfaceTextures(surfaces []*image.RGBA, maps [textureCount]*image.RGBA) ([]*image.RGBA, error) {
	if len(surfaces) != partCount {
		return nil, fmt.Errorf("expected %d surface canvases", partCount)
	}
	out := make([]*image.RGBA, textureCount)
	for ti := 0; ti < textureCount; ti++ {
		mp := maps[ti]
		if mp == nil {
			continue
		}
		dst := image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))
		mapped := 0
		for y := 0; y < canvasH; y++ {
			for x := 0; x < canvasW; x++ {
				c := mp.RGBAAt(x, y)
				packed := uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
				if packed == 0 {
					continue
				}
				r := int((packed>>20)&0x0F) - 1
				sy := int((packed >> 10) & 0x3FF)
				sx := int(packed & 0x3FF)
				if r < 0 || r >= partCount {
					continue
				}
				sc := surfaces[r].RGBAAt(sx, sy)
				if sc.A == 0 {
					sc = color.RGBA{248, 250, 252, 255}
				}
				dst.SetRGBA(x, y, sc)
				mapped++
			}
		}
		if mapped > 0 {
			out[ti] = dst
		}
	}
	return out, nil
}

func buildPreviewTriangleColors(a *App) []color.RGBA {
	colors := make([]color.RGBA, len(a.previewMesh))
	for i, t := range a.previewMesh {
		base := color.RGBA{210, 216, 224, 255}
		region := int(t.Region)
		if region >= 0 && region < partCount && a.state[region].Paint != nil {
			sx := minInt(canvasW-1, int(t.SX))
			sy := minInt(canvasH-1, int(t.SY))
			base = a.state[region].Paint.RGBAAt(sx, sy)
			for li := range a.state[region].Logos {
				l := &a.state[region].Logos[li]
				if sx < l.X || sy < l.Y || sx >= l.X+l.W || sy >= l.Y+l.H || l.W <= 0 || l.H <= 0 {
					continue
				}
				scaled := ensureLogoScaled(l)
				if scaled == nil {
					continue
				}
				lx, ly := sx-l.X, sy-l.Y
				if image.Pt(lx, ly).In(scaled.Bounds()) {
					base = alphaBlend(base, scaled.RGBAAt(lx, ly))
				}
			}
			if base.A == 0 {
				base = color.RGBA{248, 250, 252, 255}
			}
		}
		colors[i] = base
	}
	return colors
}

func renderA380PreviewSnapshot(mesh []PreviewTri, triColors []color.RGBA, yaw, pitch, zoom float64, w, h int) *image.RGBA {
	if w < 64 {
		w = 64
	}
	if h < 64 {
		h = 64
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// Fast background fill: direct pixel writes are much cheaper than SetRGBA in a tight loop.
	for i := 0; i+3 < len(dst.Pix); i += 4 {
		dst.Pix[i+0] = 245
		dst.Pix[i+1] = 247
		dst.Pix[i+2] = 250
		dst.Pix[i+3] = 255
	}
	if len(mesh) == 0 {
		return dst
	}

	minv := [3]float64{1e9, 1e9, 1e9}
	maxv := [3]float64{-1e9, -1e9, -1e9}
	for _, t := range mesh {
		for _, v := range t.V {
			for k := 0; k < 3; k++ {
				q := float64(v[k])
				if q < minv[k] {
					minv[k] = q
				}
				if q > maxv[k] {
					maxv[k] = q
				}
			}
		}
	}
	center := [3]float64{(minv[0] + maxv[0]) / 2, (minv[1] + maxv[1]) / 2, (minv[2] + maxv[2]) / 2}
	spanX := maxv[0] - minv[0]
	spanY := maxv[1] - minv[1]
	spanZ := maxv[2] - minv[2]
	maxSpan := math.Max(spanX, math.Max(spanY, spanZ))
	if maxSpan <= 0 {
		maxSpan = 1
	}
	scale := 0.88 * math.Min(float64(w), float64(h)) / maxSpan * zoom
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	zbuf := make([]float32, w*h)
	for i := range zbuf {
		zbuf[i] = -1e30
	}
	light := [3]float64{-0.25, 0.55, 0.80}
	ll := math.Sqrt(light[0]*light[0] + light[1]*light[1] + light[2]*light[2])
	for i := 0; i < 3; i++ {
		light[i] /= ll
	}

	type pv struct{ x, y, z float64 }
	for ti, t := range mesh {
		var p [3]pv
		for i, v := range t.V {
			x := float64(v[0]) - center[0]
			y := float64(v[1]) - center[1]
			z := float64(v[2]) - center[2]
			x1 := cy*x + sy*z
			z1 := -sy*x + cy*z
			y2 := cp*y - sp*z1
			z2 := sp*y + cp*z1
			p[i] = pv{float64(w)/2 + x1*scale, float64(h)/2 - y2*scale, z2}
		}
		ax := p[1].x - p[0].x
		ay := p[1].y - p[0].y
		bx := p[2].x - p[0].x
		by := p[2].y - p[0].y
		if math.Abs(ax*by-ay*bx) < 0.05 {
			continue
		}

		base := color.RGBA{210, 216, 224, 255}
		if ti < len(triColors) {
			base = triColors[ti]
		}
		ux := p[1].x - p[0].x
		uy := -(p[1].y - p[0].y)
		uz := p[1].z - p[0].z
		vx := p[2].x - p[0].x
		vy := -(p[2].y - p[0].y)
		vz := p[2].z - p[0].z
		nx := uy*vz - uz*vy
		ny := uz*vx - ux*vz
		nz := ux*vy - uy*vx
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		shade := 0.72
		if nl > 1e-8 {
			dot := (nx*light[0] + ny*light[1] + nz*light[2]) / nl
			if dot < 0 {
				dot = -dot
			}
			shade = 0.56 + 0.44*dot
		}
		col := color.RGBA{uint8(math.Min(255, float64(base.R)*shade)), uint8(math.Min(255, float64(base.G)*shade)), uint8(math.Min(255, float64(base.B)*shade)), 255}
		rasterPreviewTriangle(dst, zbuf, p[0].x, p[0].y, p[0].z, p[1].x, p[1].y, p[1].z, p[2].x, p[2].y, p[2].z, col)
	}
	return dst
}

func rasterPreviewTriangle(dst *image.RGBA, zbuf []float32, x0, y0, z0, x1, y1, z1, x2, y2, z2 float64, c color.RGBA) {
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	minx := maxInt(0, int(math.Floor(math.Min(x0, math.Min(x1, x2)))))
	maxx := minInt(w-1, int(math.Ceil(math.Max(x0, math.Max(x1, x2)))))
	miny := maxInt(0, int(math.Floor(math.Min(y0, math.Min(y1, y2)))))
	maxy := minInt(h-1, int(math.Ceil(math.Max(y0, math.Max(y1, y2)))))
	den := (y1-y2)*(x0-x2) + (x2-x1)*(y0-y2)
	if math.Abs(den) < 1e-9 {
		return
	}
	for y := miny; y <= maxy; y++ {
		py := float64(y) + 0.5
		for x := minx; x <= maxx; x++ {
			px := float64(x) + 0.5
			a := ((y1-y2)*(px-x2) + (x2-x1)*(py-y2)) / den
			b := ((y2-y0)*(px-x2) + (x0-x2)*(py-y2)) / den
			cc := 1 - a - b
			if a >= -0.0001 && b >= -0.0001 && cc >= -0.0001 {
				z := float32(a*z0 + b*z1 + cc*z2)
				idx := y*w + x
				if z > zbuf[idx] {
					zbuf[idx] = z
					pi := idx * 4
					dst.Pix[pi+0] = c.R
					dst.Pix[pi+1] = c.G
					dst.Pix[pi+2] = c.B
					dst.Pix[pi+3] = 255
				}
			}
		}
	}
}

func writeSurfaceExportFolder(root, name, reg string, textures []*image.RGBA) error {
	tex := filepath.Join(root, "PackageSources", "SimObjects", "Airplanes", slug(name), "texture."+strings.ToUpper(slug(name)))
	if err := os.MkdirAll(tex, 0755); err != nil {
		return err
	}
	written := 0
	for i, img := range textures {
		if img == nil || i >= len(textureOutputNames) {
			continue
		}
		if err := savePNG(filepath.Join(tex, textureOutputNames[i]), img); err != nil {
			return err
		}
		written++
	}
	meta := map[string]any{
		"name":          name,
		"registration":  reg,
		"version":       appVersion,
		"workflow":      "surface-projection",
		"texture_count": written,
		"note":          "User-facing surface canvases were automatically projected into the hidden A380X UV sheets using bake maps generated from the supplied Paintkit OBJ geometry and UV coordinates.",
	}
	b, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(root, "project.json"), b, 0644); err != nil {
		return err
	}
	readme := "MSFS Livery Studio v0.5.1 Surface Projection Alpha\r\n\r\nThe user-facing design was painted on simplified aircraft surfaces. The PNG files in PackageSources were generated automatically from the hidden A380X UV mapping.\r\n\r\nUse Package Tools to finalize the aircraft.cfg, texture.cfg, manifest.json and layout.json for the installed A380X version.\r\n3D Preview and automatic UV baking are alpha features and should be visually checked in the simulator before public distribution.\r\n"
	return os.WriteFile(filepath.Join(root, "README.txt"), []byte(readme), 0644)
}
