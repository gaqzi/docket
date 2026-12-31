package server_test

import (
	"encoding/json/v2"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	headBlock = regexp.MustCompile(`(?s)<head>(.*)</head>`)
	linkTag   = regexp.MustCompile(`<link\s[^>]*>`)
	tagAttr   = regexp.MustCompile(`([a-z-]+)="([^"]*)"`)
)

type link struct{ rel, href string }

type manifest struct {
	Name            string `json:"name"`
	StartURL        string `json:"start_url"`
	Display         string `json:"display"`
	ThemeColor      string `json:"theme_color"`
	BackgroundColor string `json:"background_color"`
	Icons           []struct {
		Src   string `json:"src"`
		Sizes string `json:"sizes"`
		Type  string `json:"type"`
	} `json:"icons"`
}

type servedImage struct {
	status        int
	contentType   string
	width, height int
}

// headLinks lists the links in the head of the page at path.
func (e *env) headLinks(path string) []link {
	e.t.Helper()
	got, _ := e.get(path)
	head := headBlock.FindStringSubmatch(got.body)
	require.Equal(e.t, 200, got.status, "expected GET %s to answer 200 with a head, got %q", path, got.body)
	require.NotNil(e.t, head, "expected GET %s to answer 200 with a head, got %q", path, got.body)
	var out []link
	for _, tag := range linkTag.FindAllString(head[1], -1) {
		attrs := map[string]string{}
		for _, a := range tagAttr.FindAllStringSubmatch(tag, -1) {
			attrs[a[1]] = a[2]
		}
		out = append(out, link{attrs["rel"], attrs["href"]})
	}
	return out
}

// resolve gives the path that ref, found in the document at base, points at.
func (e *env) resolve(base, ref string) string {
	e.t.Helper()
	b, err := url.Parse(base)
	require.NoError(e.t, err, "expected the base %q to parse", base)
	r, err := url.Parse(ref)
	require.NoError(e.t, err, "expected the reference %q to parse", ref)
	return b.ResolveReference(r).RequestURI()
}

// linkedPath is the path of the one link with rel in the board's head.
func (e *env) linkedPath(rel string) string {
	e.t.Helper()
	var hrefs []string
	for _, l := range e.headLinks("/") {
		if l.rel == rel {
			hrefs = append(hrefs, l.href)
		}
	}
	require.Len(e.t, hrefs, 1, "expected the board's head to link one %s, got the hrefs %q", rel, hrefs)
	require.NotEmpty(e.t, hrefs[0], "expected the board's head to link one %s, got the hrefs %q", rel, hrefs)
	return e.resolve("/", hrefs[0])
}

// manifest reads the manifest the board's head links.
func (e *env) manifest() (manifest, string) {
	e.t.Helper()
	path := e.linkedPath("manifest")
	got, _ := e.get(path)
	var m manifest
	require.Equal(e.t, 200, got.status, "expected a manifest at %s, got %q", path, got.body)
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &m), "expected a manifest at %s, got %q", path, got.body)
	return m, path
}

// iconPaths maps each manifest icon's sizes, and "apple-touch-icon", to the
// path of its image.
func (e *env) iconPaths() map[string]string {
	e.t.Helper()
	m, base := e.manifest()
	out := map[string]string{"apple-touch-icon": e.linkedPath("apple-touch-icon")}
	for _, icon := range m.Icons {
		out[icon.Sizes] = e.resolve(base, icon.Src)
	}
	return out
}

// iconEntries lists each manifest icon's sizes and type, sorted.
func iconEntries(m manifest) []string {
	out := []string{}
	for _, icon := range m.Icons {
		out = append(out, icon.Sizes+" "+icon.Type)
	}
	slices.Sort(out)
	return out
}

// png fetches path and decodes it as a PNG.
func (e *env) png(path string) (image.Image, servedImage) {
	e.t.Helper()
	got, header := e.get(path)
	img, err := png.Decode(strings.NewReader(got.body))
	require.NoError(e.t, err, "expected a PNG at %s, got status %d", path, got.status)
	size := img.Bounds().Size()
	return img, servedImage{got.status, header.Get("Content-Type"), size.X, size.Y}
}

func TestServer_serves_the_manifest_the_board_head_links_as_a_manifest(t *testing.T) {
	e := fresh(t)

	got, header := e.get(e.linkedPath("manifest"))

	require.Equal(t, []any{200, "application/manifest+json"}, []any{got.status, header.Get("Content-Type")}, "expected status and content type of the manifest")
}

func TestServer_the_manifest_opens_docket_in_its_own_window_in_the_light_theme_with_two_icons(t *testing.T) {
	e := fresh(t)

	m, _ := e.manifest()

	require.Equal(t,
		[]any{"docket", "/", "standalone", "#eeeeee", "#eeeeee", []string{"192x192 image/png", "512x512 image/png"}},
		[]any{m.Name, m.StartURL, m.Display, m.ThemeColor, m.BackgroundColor, iconEntries(m)},
		"expected name, start address, display mode, theme and background colours and icon sizes and types")
}

func TestServer_serves_each_manifest_icon_and_the_apple_touch_icon_as_a_png_of_its_size(t *testing.T) {
	tests := []struct {
		icon string
		want servedImage
	}{
		{"192x192", servedImage{200, "image/png", 192, 192}},
		{"512x512", servedImage{200, "image/png", 512, 512}},
		{"apple-touch-icon", servedImage{200, "image/png", 180, 180}},
	}

	for _, tt := range tests {
		t.Run(tt.icon, func(t *testing.T) {
			e := fresh(t)

			_, got := e.png(e.iconPaths()[tt.icon])

			require.Equal(t, tt.want, got, "expected the served "+tt.icon+" icon")
		})
	}
}

const (
	inkLevel    = 0x11
	groundLevel = 0xee
)

// drawing is what an icon's pixels show.
type drawing struct {
	// opaqueGreys: every pixel is opaque and a grey from ink to ground.
	opaqueGreys   bool
	groundCorners bool
	solidInk      bool
	// picture samples the centre of each cell of a 10 by 10 grid: "#" for a
	// grey nearer black than mid grey, "." for any other.
	picture []string
}

func drawingOf(t *testing.T, img image.Image) drawing {
	t.Helper()
	b := img.Bounds()
	at := func(x, y int) color.NRGBA {
		t.Helper()
		c, ok := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
		// Checked here so that a passing pixel costs no call.
		if !ok {
			require.FailNow(t, "expected the NRGBA model to give an NRGBA colour")
		}
		return c
	}
	d := drawing{opaqueGreys: true, groundCorners: true}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := at(x, y)
			if c.A != 0xff || c.R != c.G || c.G != c.B || c.R < inkLevel || c.R > groundLevel {
				d.opaqueGreys = false
			}
			d.solidInk = d.solidInk || c == color.NRGBA{inkLevel, inkLevel, inkLevel, 0xff}
		}
	}
	for _, p := range []image.Point{b.Min, {b.Max.X - 1, b.Min.Y}, {b.Min.X, b.Max.Y - 1}, b.Max.Sub(image.Pt(1, 1))} {
		d.groundCorners = d.groundCorners && at(p.X, p.Y) == color.NRGBA{groundLevel, groundLevel, groundLevel, 0xff}
	}
	for row := range 10 {
		line := ""
		for col := range 10 {
			c := at(b.Min.X+(2*col+1)*b.Dx()/20, b.Min.Y+(2*row+1)*b.Dy()/20)
			if c.R < 0x80 {
				line += "#"
			} else {
				line += "."
			}
		}
		d.picture = append(d.picture, line)
	}
	return d
}

func TestServer_each_icon_shows_a_d_in_ink_on_the_board_ground_with_no_transparent_pixel(t *testing.T) {
	tests := []struct {
		name, icon string
	}{
		{"the 192 pixel icon", "192x192"},
		{"the 512 pixel icon", "512x512"},
		{"the apple touch icon", "apple-touch-icon"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := fresh(t)

			img, _ := e.png(e.iconPaths()[tt.icon])

			got := drawingOf(t, img)

			want := drawing{
				opaqueGreys:   true,
				groundCorners: true,
				solidInk:      true,
				picture: []string{
					"..........",
					"..........",
					"......#...",
					"......#...",
					"....###...",
					"...#..#...",
					"...#..#...",
					"....###...",
					"..........",
					"..........",
				},
			}
			require.Equal(t, want, got, "expected an opaque d in ink on ground in "+tt.name)
		})
	}
}

// installLinks lists the links to a manifest or an icon.
func installLinks(links []link) []link {
	out := []link{}
	for _, l := range links {
		if strings.Contains(l.rel, "manifest") || strings.Contains(l.rel, "icon") {
			out = append(out, l)
		}
	}
	return out
}

func TestServer_the_style_guide_head_links_neither_the_manifest_nor_an_icon(t *testing.T) {
	e := fresh(t)

	links := e.headLinks("/_internal/style-guide/")

	got := installLinks(links)

	require.Equal(t, []link{}, got, "expected no manifest or icon link in the style guide's head")
}
