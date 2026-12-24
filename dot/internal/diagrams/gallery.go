package diagrams

import (
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	galleryLimit   = 15 * 1024 * 1024
	galleryColumns = 3
	galleryStyle   = `
* { box-sizing: border-box; }
body { margin: 0; padding: 24px; background: #F1F3F4; color: #202124;
  font-family: "Google Sans", Roboto, "Segoe UI", Helvetica, Arial, sans-serif; }
h1 { margin: 0 0 16px; font-size: 20px; }
.grid { display: grid; grid-template-columns: repeat(COLUMNS, minmax(0, 1fr)); gap: 16px; }
figure { margin: 0; background: #FFFFFF; border: 1px solid #9AA0A6; border-radius: 12px; overflow: hidden; }
.pair { display: grid; grid-template-columns: 1fr 1fr; }
.pair div { height: 180px; display: flex; align-items: center; justify-content: center; padding: 12px; }
.light { background: #FFFFFF; } .dark { background: #202124; }
img { max-width: 100%; max-height: 100%; object-fit: contain; }
figcaption { padding: 8px 12px; font-size: 14px; border-top: 1px solid #9AA0A6; }
b { color: #174EA6; margin-right: 8px; }
`
)

var (
	variantNumberRE  = regexp.MustCompile(`(?i)^v(\d+)`)
	galleryMIMETypes = map[string]string{
		".svg":  "image/svg+xml",
		".png":  "image/png",
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".webp": "image/webp",
		".gif":  "image/gif",
	}
)

// GalleryOptions configures `dot tool diagrams gallery`.
type GalleryOptions struct {
	Folder string
	Title  string
	PNG    bool
	AsJSON bool
}

type variantItem struct {
	label string
	path  string
	name  string
	num   int
	hasN  bool
	size  int64
}

func compareVariants(a, b variantItem) int {
	if a.hasN != b.hasN {
		if a.hasN {
			return -1
		}
		return 1
	}
	if a.hasN && a.num != b.num {
		return a.num - b.num
	}
	return strings.Compare(a.name, b.name)
}

func makeVariantItem(folder string, e os.DirEntry) (variantItem, bool) {
	full := filepath.Join(folder, e.Name())
	info, lerr := os.Lstat(full)
	if lerr != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return variantItem{}, false
	}
	ext := strings.ToLower(filepath.Ext(e.Name()))
	if _, ok := galleryMIMETypes[ext]; !ok {
		return variantItem{}, false
	}
	stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
	if stem == "gallery" {
		return variantItem{}, false
	}
	it := variantItem{path: full, name: e.Name(), size: info.Size()}
	if m := variantNumberRE.FindStringSubmatch(stem); m != nil {
		if n, perr := strconv.Atoi(m[1]); perr == nil {
			it.num = n
			it.hasN = true
		}
	}
	return it, true
}

func listVariants(folder string) ([]variantItem, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var items []variantItem
	for _, e := range entries {
		if it, ok := makeVariantItem(folder, e); ok {
			items = append(items, it)
		}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("no .gif, .jpeg, .jpg, .png, .svg, .webp files in %s", folder)
	}
	slices.SortFunc(items, compareVariants)
	for i := range items {
		if items[i].hasN {
			items[i].label = fmt.Sprintf("v%02d", items[i].num)
		} else {
			items[i].label = fmt.Sprintf("#%d", i+1)
		}
	}
	return items, nil
}

func buildGallerySheet(title string, items []variantItem) (string, error) {
	var total int64
	for _, it := range items {
		total += it.size
	}
	if total*8/3 > galleryLimit {
		return "", fmt.Errorf("variants total %d bytes and embed as at least %d bytes, over the %d-byte sheet limit; split the folder", total, total*8/3, galleryLimit)
	}
	var figs strings.Builder
	for _, it := range items {
		raw, err := os.ReadFile(it.path)
		if err != nil {
			return "", err
		}
		kind := galleryMIMETypes[strings.ToLower(filepath.Ext(it.name))]
		src := "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(raw)
		escName := html.EscapeString(it.name)
		img := `<img src="` + src + `" alt="` + escName + `">`
		fmt.Fprintf(&figs, `<figure><div class="pair"><div class="light">%s</div><div class="dark">%s</div></div><figcaption><b>%s</b>%s</figcaption></figure>`, img, img, it.label, escName)
	}
	style := strings.ReplaceAll(galleryStyle, "COLUMNS", strconv.Itoa(galleryColumns))
	escTitle := html.EscapeString(title)
	page := `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>` + escTitle + `</title><style>` + style + `</style></head><body><h1>` + escTitle + `</h1><div class="grid">` + figs.String() + `</div></body></html>` + "\n"
	if len(page) > galleryLimit {
		return "", fmt.Errorf("sheet is %d bytes, over the %d-byte limit; split the folder", len(page), galleryLimit)
	}
	return page, nil
}

// RunGallery executes `dot tool diagrams gallery`.
func RunGallery(ctx context.Context, state *dotcli.State, opts GalleryOptions) error {
	title := opts.Title
	if title == "" {
		title = "Variants"
	}
	items, err := listVariants(opts.Folder)
	if err != nil {
		return fmt.Errorf("gallery error: %w", err)
	}
	page, err := buildGallerySheet(title, items)
	if err != nil {
		return fmt.Errorf("gallery error: %w", err)
	}
	pagePath := filepath.Join(opts.Folder, "gallery.html")
	if err := fsx.WriteAtomicFile(pagePath, []byte(page), 0o600); err != nil {
		return fmt.Errorf("gallery error: %w", err)
	}
	var pngOut string
	if opts.PNG {
		height := float64(128 + int(math.Ceil(float64(len(items))/float64(galleryColumns)))*260)
		pngPath := strings.TrimSuffix(pagePath, filepath.Ext(pagePath)) + ".png"
		pngOut, err = chromeScreenshot(ctx, state.Runner, pagePath, pngPath, 1440, height, "", "")
		if err != nil {
			return fmt.Errorf("gallery error: %w", err)
		}
	}
	if opts.AsJSON {
		names := make([]string, len(items))
		for i, it := range items {
			names[i] = it.name
		}
		return report.WriteJSON(state.Stdout, struct {
			Folder   string   `json:"folder"`
			HTML     string   `json:"html"`
			PNG      string   `json:"png,omitempty"`
			Variants []string `json:"variants"`
		}{
			Folder:   opts.Folder,
			HTML:     pagePath,
			PNG:      pngOut,
			Variants: names,
		})
	}
	if _, err := fmt.Fprintf(state.Stdout, "Wrote %s with %d variants.\n", pagePath, len(items)); err != nil {
		return err
	}
	if pngOut != "" {
		_, err = fmt.Fprintf(state.Stdout, "Wrote %s.\n", pngOut)
		return err
	}
	return nil
}
