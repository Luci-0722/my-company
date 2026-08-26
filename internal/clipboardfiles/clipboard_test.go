package clipboardfiles

import (
	"os"
	"path/filepath"
	"testing"
)

type fakeReader struct {
	supported bool
	paths     []string
	err       error
}

func (reader fakeReader) Supported() bool { return reader.supported }
func (reader fakeReader) ReadPaths() ([]string, error) {
	return reader.paths, reader.err
}

func TestCollectCleansDeduplicatesAndFiltersPaths(t *testing.T) {
	directory := t.TempDir()
	filePath := filepath.Join(directory, "空 格-符号#文件.txt")
	if err := os.WriteFile(filePath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := Collect(fakeReader{supported: true, paths: []string{
		filePath, filepath.Join(directory, ".", filepath.Base(filePath)), directory, filepath.Join(directory, "missing.txt"), "relative.txt",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("files = %#v", files)
	}
	if files[0].Path != filePath || files[0].Name != filepath.Base(filePath) || files[0].SizeBytes != 5 {
		t.Fatalf("file = %#v", files[0])
	}
}

func TestValidatePreservesSymlinkPathForRegularTarget(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "target.txt")
	link := filepath.Join(directory, "引用.txt")
	if err := os.WriteFile(target, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("当前环境不支持符号链接: %v", err)
	}
	file, err := Validate(link)
	if err != nil {
		t.Fatal(err)
	}
	if file.Path != link || file.Name != filepath.Base(link) || file.SizeBytes != 7 {
		t.Fatalf("file = %#v", file)
	}
}

func TestCollectUnsupportedReturnsEmptyList(t *testing.T) {
	files, err := Collect(fakeReader{supported: false, paths: []string{"should-not-read"}})
	if err != nil || len(files) != 0 {
		t.Fatalf("files=%#v err=%v", files, err)
	}
}
