package manuscript

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"time"
)

// File is one file in an export bundle or a build folder.
type File struct {
	Path string
	Data []byte
}

// SHA256 returns the lowercase hex SHA-256 of data.
func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// MaxBundleBytes bounds an export bundle before compression.
const MaxBundleBytes = 200 << 20

// Zip writes files in path order with one fixed timestamp, so the same
// inputs always produce the same bytes and the same hash.
func Zip(files []File, modified time.Time) ([]byte, error) {
	sorted := append([]File(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	total := 0
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	seen := map[string]bool{}
	for _, f := range sorted {
		if seen[f.Path] {
			return nil, errors.New("duplicate path in bundle: " + f.Path)
		}
		seen[f.Path] = true
		total += len(f.Data)
		if total > MaxBundleBytes {
			return nil, errors.New("export bundle exceeds 200 MiB")
		}
		header := &zip.FileHeader{Name: f.Path, Method: zip.Deflate, Modified: modified.UTC()}
		header.SetMode(0o644)
		out, err := w.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err = out.Write(f.Data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
