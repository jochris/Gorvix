package files

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// compressSource is one validated file or folder ready to zip.
type compressSource struct {
	rel  string
	abs  string
	base string
	info fs.FileInfo
}

func (m *Manager) resolveCompressSource(p string) (compressSource, error) {
	rel, abs, err := m.resolve(p)
	if err != nil {
		return compressSource{}, err
	}
	if rel == "" {
		return compressSource{}, ErrInvalidPath
	}
	info, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return compressSource{}, ErrNotFound
		}
		return compressSource{}, err
	}
	if info.Mode()&fs.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
		return compressSource{}, fmt.Errorf("%w: hanya file atau folder biasa yang bisa di-compress", ErrInvalidArchive)
	}
	return compressSource{rel: rel, abs: abs, base: path.Base(rel), info: info}, nil
}

func parentRelOf(rel string) string {
	parent := path.Dir(rel)
	if parent == "." {
		return ""
	}
	return parent
}

// compressSources zips sources (all in one folder) into outBase.zip in
// that folder, auto-renaming " (1)", " (2)", ... so an existing archive
// is never overwritten. Symlinks and special files inside folders are
// skipped, never followed. A partial archive is removed on failure.
func (m *Manager) compressSources(sources []compressSource, outBase string) (CompressResult, error) {
	parentRel := parentRelOf(sources[0].rel)
	parentAbs := filepath.Dir(sources[0].abs)

	var out *os.File
	var outName string
	for i := 0; ; i++ {
		outName = outBase + ".zip"
		if i > 0 {
			outName = fmt.Sprintf("%s (%d).zip", outBase, i)
		}
		if parentRel == "" && outName == ProtectedName {
			continue
		}
		f, err := os.OpenFile(filepath.Join(parentAbs, outName),
			os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			out = f
			break
		}
		if !os.IsExist(err) {
			return CompressResult{}, err
		}
		if i > 999 {
			return CompressResult{}, ErrExists
		}
	}
	outAbs := filepath.Join(parentAbs, outName)
	fail := func(err error) (CompressResult, error) {
		out.Close()
		os.Remove(outAbs)
		return CompressResult{}, err
	}

	zw := zip.NewWriter(out)
	result := CompressResult{}
	var total int64
	addFile := func(name, fileAbs string, fi fs.FileInfo) error {
		header, err := zip.FileInfoHeader(fi)
		if err != nil {
			return err
		}
		header.Name = name
		header.Method = zip.Deflate
		w, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		f, err := os.Open(fileAbs)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(w, io.LimitReader(f, fi.Size()+1))
		return err
	}
	addEntry := func(name, fileAbs string, fi fs.FileInfo) error {
		if result.Entries >= MaxArchiveEntries {
			return fmt.Errorf("%w: isi lebih dari %d entri", ErrTooLarge, MaxArchiveEntries)
		}
		if fi.IsDir() {
			header, err := zip.FileInfoHeader(fi)
			if err != nil {
				return err
			}
			header.Name = name + "/"
			if _, err := zw.CreateHeader(header); err != nil {
				return err
			}
		} else {
			total += fi.Size()
			if total > MaxCompressBytes {
				return fmt.Errorf("%w: isi lebih dari %d GB, terlalu besar untuk di-compress", ErrTooLarge, MaxCompressBytes>>30)
			}
			if err := addFile(name, fileAbs, fi); err != nil {
				return err
			}
		}
		result.Entries++
		return nil
	}

	for _, src := range sources {
		if !src.info.IsDir() {
			if err := addEntry(src.base, src.abs, src.info); err != nil {
				return fail(err)
			}
			continue
		}
		walkErr := filepath.WalkDir(src.abs, func(current string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			relToSource, err := filepath.Rel(src.abs, current)
			if err != nil {
				return err
			}
			name := src.base
			if relToSource != "." {
				name = src.base + "/" + filepath.ToSlash(relToSource)
			}
			// The protected log only lives at the workdir root, which is
			// never inside a compressed folder, but never include it.
			if parentRel == "" && relToSource == "." && src.base == ProtectedName {
				result.Skipped++
				return filepath.SkipDir
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			switch {
			case d.Type()&fs.ModeSymlink != 0:
				result.Skipped++
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			case d.IsDir() || fi.Mode().IsRegular():
				return addEntry(name, current, fi)
			default:
				result.Skipped++
				return nil
			}
		})
		if walkErr != nil {
			return fail(walkErr)
		}
	}
	if err := zw.Close(); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		os.Remove(outAbs)
		return CompressResult{}, err
	}
	if stat, err := os.Stat(outAbs); err == nil {
		result.Size = stat.Size()
	}
	result.Path = outName
	if parentRel != "" {
		result.Path = parentRel + "/" + outName
	}
	return result, nil
}

// Compress zips one file or folder into "<name>.zip" beside it.
func (m *Manager) Compress(p string) (CompressResult, error) {
	src, err := m.resolveCompressSource(p)
	if err != nil {
		return CompressResult{}, err
	}
	return m.compressSources([]compressSource{src}, src.base)
}

// CompressMany zips several files/folders from one folder into a single
// archive.zip in that folder. Paths must be unique and share one parent
// folder, matching a multi-select in the file manager.
func (m *Manager) CompressMany(paths []string) (CompressResult, error) {
	if len(paths) == 0 {
		return CompressResult{}, ErrInvalidPath
	}
	if len(paths) > MaxArchiveEntries {
		return CompressResult{}, fmt.Errorf("%w: terlalu banyak item dipilih", ErrTooLarge)
	}
	sources := make([]compressSource, 0, len(paths))
	seen := map[string]bool{}
	parent := ""
	for i, p := range paths {
		src, err := m.resolveCompressSource(p)
		if err != nil {
			return CompressResult{}, err
		}
		if seen[src.rel] {
			return CompressResult{}, fmt.Errorf("%w: %q dipilih dua kali", ErrInvalidPath, src.base)
		}
		seen[src.rel] = true
		if i == 0 {
			parent = parentRelOf(src.rel)
		} else if parentRelOf(src.rel) != parent {
			return CompressResult{}, fmt.Errorf("%w: item terpilih harus satu folder yang sama", ErrInvalidPath)
		}
		if strings.Contains(src.base, "/") {
			return CompressResult{}, ErrInvalidPath
		}
		sources = append(sources, src)
	}
	if len(sources) == 1 {
		return m.compressSources(sources, sources[0].base)
	}
	return m.compressSources(sources, "archive")
}

// RemoveMany deletes several files/folders. Every path is validated
// (exists, not root, not protected) before anything is deleted, so a
// bad item in the selection deletes nothing.
func (m *Manager) RemoveMany(paths []string) (int, error) {
	if len(paths) == 0 {
		return 0, ErrInvalidPath
	}
	if len(paths) > MaxArchiveEntries {
		return 0, fmt.Errorf("%w: terlalu banyak item dipilih", ErrTooLarge)
	}
	seen := map[string]bool{}
	targets := make([]string, 0, len(paths))
	for _, p := range paths {
		rel, abs, err := m.resolve(p)
		if err != nil {
			return 0, err
		}
		if rel == "" {
			return 0, ErrInvalidPath
		}
		if seen[rel] {
			continue
		}
		seen[rel] = true
		if _, err := os.Lstat(abs); err != nil {
			return 0, ErrNotFound
		}
		targets = append(targets, abs)
	}
	// A selected folder already covers selected children; removing the
	// parent first would make the child removal a no-op error path.
	deleted := 0
	for _, abs := range targets {
		if err := os.RemoveAll(abs); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}
