package epub

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ezpub/internal/book"
)

func TestCoverNameAvoidsIllustrationCollisions(t *testing.T) {
	dir := t.TempDir()
	var images []string
	for _, name := range []string{"cover.png", "cover-1.png"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		images = append(images, path)
	}
	bk, err := book.FromText("第一章\n正文", book.TextOptions{
		Title: "測試", CoverPath: images[0], Images: images,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "book.epub")
	if err := Write(path, bk); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	seen := map[string]bool{}
	for _, f := range z.File {
		if seen[f.Name] {
			t.Fatalf("重複 ZIP 路徑：%s", f.Name)
		}
		seen[f.Name] = true
	}
	for _, name := range []string{"cover.png", "cover-1.png", "cover-2.png"} {
		if !seen["EPUB/images/"+name] {
			t.Fatalf("未保留圖片：%s", name)
		}
	}
	if !strings.Contains(readZipEntry(t, path, "EPUB/content.opf"), `href="images/cover-2.png"`) ||
		!strings.Contains(readZipEntry(t, path, "EPUB/text/cover.xhtml"), `../images/cover-2.png`) {
		t.Fatal("封面 OPF 或 XHTML 未同步新路徑")
	}
	for _, name := range []string{"cover.png", "cover-1.png"} {
		if readZipEntry(t, path, "EPUB/images/"+name) != name {
			t.Fatalf("插圖內容被覆寫：%s", name)
		}
	}
}
