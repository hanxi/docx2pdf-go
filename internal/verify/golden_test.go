package verify

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestGoldenSnapshots renders the selected cases from scratch. The human
// review directory out/ may be stale, incomplete or absent on a clean checkout.
func TestGoldenSnapshots(t *testing.T) {
	update := os.Getenv("UPDATE_GOLDEN") == "1"
	if os.Getenv("GOLDEN") != "1" && !update {
		t.Skip("set GOLDEN=1 to compare snapshots or UPDATE_GOLDEN=1 to refresh them")
	}
	requireVerifyTools(t)
	outRoot := t.TempDir()
	goldenRoot := mustAbs(t, "golden")
	cases := allCases()
	known := make(map[string]bool, len(cases))
	for _, c := range cases {
		if known[c.name] {
			t.Fatalf("duplicate snapshot case %s", c.name)
		}
		known[c.name] = true
	}
	dirs, err := os.ReadDir(goldenRoot)
	if err != nil && !(update && os.IsNotExist(err)) {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		if dir.IsDir() && !known[dir.Name()] {
			t.Errorf("%s has snapshots but no verification case", dir.Name())
		}
	}

	var pending []caseResult
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := runCase(t, c, outRoot)
			if t.Failed() {
				return
			}
			if update {
				pending = append(pending, res)
				return
			}
			goldenDir := filepath.Join(goldenRoot, c.name)
			if err := checkSnapshotPages(goldenDir, res.pngPaths); err != nil {
				t.Fatal(err)
			}
			// Allow minor antialiasing differences between Poppler versions.
			const threshold = 0.02
			for _, page := range res.pngPaths {
				cur := filepath.Join(outRoot, c.name, page)
				diff, err := pngL1Diff(cur, filepath.Join(goldenDir, page))
				if err != nil {
					t.Errorf("%s: %v", page, err)
				} else if diff > threshold {
					t.Errorf("%s/%s: diff %.4f > threshold %.4f", c.name, page, diff, threshold)
				} else {
					t.Logf("%s/%s: diff %.4f (ok)", c.name, page, diff)
				}
			}
		})
	}

	// Never update references from a failed run, or touch cases excluded by -run.
	if update && !t.Failed() {
		for _, res := range pending {
			if err := updateSnapshots(filepath.Join(outRoot, res.name), filepath.Join(goldenRoot, res.name), res.pngPaths); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func checkSnapshotPages(dir string, rendered []string) error {
	refs, err := listPNGs(dir)
	if err != nil {
		return err
	}
	if len(rendered) == 0 || !slices.Equal(rendered, refs) {
		return fmt.Errorf("%s: rendered pages %v, expected %v", dir, rendered, refs)
	}
	return nil
}

func updateSnapshots(src, dst string, pages []string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	previous, err := listPNGs(dst)
	if err != nil {
		return err
	}
	for _, page := range pages {
		if err := copyFile(filepath.Join(src, page), filepath.Join(dst, page)); err != nil {
			return err
		}
	}
	for _, page := range previous {
		if strings.HasPrefix(page, "page-") && !slices.Contains(pages, page) {
			if err := os.Remove(filepath.Join(dst, page)); err != nil {
				return err
			}
		}
	}
	return nil
}

func TestSnapshotPages(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	pages := []string{"page-1.png", "page-2.png"}
	for _, page := range pages {
		if err := os.WriteFile(filepath.Join(src, page), []byte(page), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkSnapshotPages(dst, nil); err == nil {
		t.Fatal("empty output and references passed")
	}
	if err := checkSnapshotPages(dst, pages); err == nil {
		t.Fatal("missing references passed")
	}
	if files, err := os.ReadDir(dst); err != nil || len(files) != 0 {
		t.Fatalf("comparison must leave references untouched, got %v (%v)", files, err)
	}
	if err := updateSnapshots(src, dst, pages); err != nil {
		t.Fatal(err)
	}
	if err := checkSnapshotPages(dst, pages); err != nil {
		t.Fatal(err)
	}
	if err := checkSnapshotPages(dst, pages[:1]); err == nil {
		t.Fatal("missing rendered page passed")
	}
	if err := updateSnapshots(src, dst, pages[:1]); err != nil {
		t.Fatal(err)
	}
	if err := checkSnapshotPages(dst, pages[:1]); err != nil {
		t.Fatalf("stale reference after explicit update: %v", err)
	}
	if err := checkSnapshotPages(dst, pages); err == nil {
		t.Fatal("unexpected extra page passed")
	}
}

// pngL1Diff returns the mean per-pixel L1 distance between two PNGs, scaled
// to [0,1]. Returns 1.0 (max different) if dimensions don't match.
//
// We deliberately do not use SSIM or a perceptual metric — for catching the
// kinds of regression we're protecting against (a feature stops rendering,
// fonts change, layout shifts), simple L1 is sensitive enough and trivial
// to debug.
func pngL1Diff(aPath, bPath string) (float64, error) {
	a, err := loadPNG(aPath)
	if err != nil {
		return 0, err
	}
	b, err := loadPNG(bPath)
	if err != nil {
		return 0, err
	}
	if a.Bounds().Size() != b.Bounds().Size() {
		return 1.0, nil
	}
	bounds := a.Bounds()
	var sum int64
	var n int64
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			ar, ag, ab, _ := a.At(x, y).RGBA()
			br, bg, bb, _ := b.At(x, y).RGBA()
			sum += abs64(int64(ar) - int64(br))
			sum += abs64(int64(ag) - int64(bg))
			sum += abs64(int64(ab) - int64(bb))
			n += 3
		}
	}
	if n == 0 {
		return 0, nil
	}
	// Each channel is in [0, 65535] after RGBA(). Normalize to [0, 1].
	return float64(sum) / (float64(n) * 65535), nil
}

func loadPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

func abs64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
