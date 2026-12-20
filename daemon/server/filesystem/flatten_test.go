package filesystem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFlattenCopiesSnapshotFiles(t *testing.T) {
	root := t.TempDir()
	high := filepath.Join(root, "high", "world")
	low := filepath.Join(root, "low", "world")
	base := filepath.Join(t.TempDir(), "volume")
	dest := filepath.Join(t.TempDir(), "layer")
	for _, dir := range []string{high, low, base, dest} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(low, "only.txt"), "low-only")
	writeFile(t, filepath.Join(low, "both.txt"), "from-low")
	writeFile(t, filepath.Join(high, "both.txt"), "from-high")
	writeFile(t, filepath.Join(base, "blueprint.txt"), "template")
	if err := os.Mkdir(filepath.Join(low, "emptydir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("only.txt", filepath.Join(low, "link")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dest, "both.txt"), "upper")
	writeFile(t, filepath.Join(dest, "fresh.txt"), "fresh")

	layer := CapturedLayer{Size: int64(len("upper") + len("fresh"))}
	if err := flattenLayer(dest, &layer, []string{high, low, base}, root); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, filepath.Join(dest, "both.txt")); got != "upper" {
		t.Fatalf("both.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "only.txt")); got != "low-only" {
		t.Fatalf("only.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "fresh.txt")); got != "fresh" {
		t.Fatalf("fresh.txt = %q", got)
	}
	if _, err := os.Lstat(filepath.Join(dest, "blueprint.txt")); !os.IsNotExist(err) {
		t.Fatalf("blueprint file was copied: %v", err)
	}
	info, err := os.Stat(filepath.Join(dest, "emptydir"))
	if err != nil || !info.IsDir() {
		t.Fatalf("emptydir: %v", err)
	}
	link, err := os.Readlink(filepath.Join(dest, "link"))
	if err != nil || link != "only.txt" {
		t.Fatalf("link %q %v", link, err)
	}
	if len(layer.Lowers) != 1 || layer.Lowers[0] != base {
		t.Fatalf("lowers %v", layer.Lowers)
	}
	if layer.Size != int64(len("upper")+len("fresh")+len("low-only")) {
		t.Fatalf("size %d", layer.Size)
	}
	if len(layer.Symlinks) != 1 || layer.Symlinks[0].Path != "link" || layer.Symlinks[0].Target != "only.txt" {
		t.Fatalf("symlinks %+v", layer.Symlinks)
	}
	if !contains(layer.Dirs, "emptydir") {
		t.Fatalf("dirs %v", layer.Dirs)
	}
}

func TestFlattenWhiteouts(t *testing.T) {
	root := t.TempDir()
	high := filepath.Join(root, "high", "world")
	low := filepath.Join(root, "low", "world")
	base := filepath.Join(t.TempDir(), "volume")
	dest := filepath.Join(t.TempDir(), "layer")
	for _, dir := range []string{high, low, base, dest} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(low, "deleted.txt"), "resurrect")
	writeFile(t, filepath.Join(low, "region.txt"), "old-region")
	writeFile(t, filepath.Join(low, "server.properties"), "changed")
	writeFile(t, filepath.Join(base, "config.txt"), "blueprint-config")
	writeFile(t, filepath.Join(base, "server.properties"), "blueprint-properties")
	if err := writeWhiteout(dest, "deleted.txt"); err != nil {
		t.Skip(err)
	}
	if err := writeWhiteout(dest, "config.txt"); err != nil {
		t.Skip(err)
	}
	if err := writeWhiteout(high, "region.txt"); err != nil {
		t.Skip(err)
	}
	if err := writeWhiteout(high, "server.properties"); err != nil {
		t.Skip(err)
	}

	layer := CapturedLayer{Whiteouts: []string{"deleted.txt", "config.txt"}}
	if err := flattenLayer(dest, &layer, []string{high, low, base}, root); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"deleted.txt", "region.txt"} {
		if _, err := os.Lstat(filepath.Join(dest, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still present: %v", name, err)
		}
	}
	if ok, err := isWhiteout(filepath.Join(dest, "config.txt")); err != nil || !ok {
		t.Fatalf("config whiteout: %v %v", ok, err)
	}
	if ok, err := isWhiteout(filepath.Join(dest, "server.properties")); err != nil || !ok {
		t.Fatalf("properties whiteout: %v %v", ok, err)
	}
	if !contains(layer.Whiteouts, "config.txt") || !contains(layer.Whiteouts, "server.properties") || contains(layer.Whiteouts, "deleted.txt") || contains(layer.Whiteouts, "region.txt") {
		t.Fatalf("whiteouts %v", layer.Whiteouts)
	}
}

func TestFlattenOpaqueDirHidesChildren(t *testing.T) {
	root := t.TempDir()
	low := filepath.Join(root, "low", "world")
	base := filepath.Join(t.TempDir(), "volume")
	dest := filepath.Join(t.TempDir(), "layer")
	for _, dir := range []string{filepath.Join(low, "region"), filepath.Join(dest, "region"), base} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(low, "region", "covered.mca"), "hidden")
	writeFile(t, filepath.Join(low, "kept.txt"), "visible")
	writeFile(t, filepath.Join(dest, "region", "kept.mca"), "kept")
	marks := useOpaqueMarks(t)
	marks[filepath.Join(dest, "region")] = true

	layer := CapturedLayer{
		Opaque: []string{"region"},
		Dirs:   []string{"region"},
		Size:   int64(len("kept")),
	}
	if err := flattenLayer(dest, &layer, []string{low, base}, root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dest, "region", "covered.mca")); !os.IsNotExist(err) {
		t.Fatalf("covered file returned: %v", err)
	}
	if got := readFile(t, filepath.Join(dest, "region", "kept.mca")); got != "kept" {
		t.Fatalf("kept.mca = %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "kept.txt")); got != "visible" {
		t.Fatalf("kept.txt = %q", got)
	}
	if !contains(layer.Opaque, "region") {
		t.Fatalf("opaque %v", layer.Opaque)
	}
	if len(layer.Lowers) != 1 || layer.Lowers[0] != base {
		t.Fatalf("lowers %v", layer.Lowers)
	}
}

func TestFlattenLowerOpaqueHidesLowerSnapshot(t *testing.T) {
	root := t.TempDir()
	high := filepath.Join(root, "high", "world", "region")
	low := filepath.Join(root, "low", "world", "region")
	base := filepath.Join(t.TempDir(), "volume")
	dest := filepath.Join(t.TempDir(), "layer")
	for _, dir := range []string{high, low, base, dest} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(high, "kept.mca"), "kept")
	writeFile(t, filepath.Join(low, "covered.mca"), "hidden")
	marks := useOpaqueMarks(t)
	marks[high] = true

	var layer CapturedLayer
	if err := flattenLayer(dest, &layer, []string{filepath.Dir(high), filepath.Dir(low), base}, root); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dest, "region", "kept.mca")); got != "kept" {
		t.Fatalf("kept.mca = %q", got)
	}
	if _, err := os.Lstat(filepath.Join(dest, "region", "covered.mca")); !os.IsNotExist(err) {
		t.Fatalf("covered file returned: %v", err)
	}
	if !contains(layer.Opaque, "region") {
		t.Fatalf("opaque %v", layer.Opaque)
	}
}

func useOpaqueMarks(t *testing.T) map[string]bool {
	t.Helper()
	marks := map[string]bool{}
	prevRead, prevWrite := isOpaque, setOpaque
	t.Cleanup(func() {
		isOpaque = prevRead
		setOpaque = prevWrite
	})
	isOpaque = func(path string) (bool, error) {
		return marks[path], nil
	}
	setOpaque = func(path string) error {
		marks[path] = true
		return nil
	}
	return marks
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
