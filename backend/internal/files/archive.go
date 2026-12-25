package files

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Archive limits. Uploads cap at 100 MB per file, so 1 GiB of extracted
// or compressed content is generous for a bot/website project while
// still stopping decompression bombs from filling the disk.
const (
	MaxExtractBytes   = 1 << 30 // 1 GiB total uncompressed
	MaxCompressBytes  = 1 << 30 // 1 GiB total source content
	MaxArchiveEntries = 10000
)

var ErrInvalidArchive = errors.New("arsip tidak valid atau tidak aman")

// ExtractResult reports what an extract wrote.
type ExtractResult struct {
	Path    string `json:"path"` // destination folder, "" = workdir root
	Entries int    `json:"entries"`
	Bytes   int64  `json:"bytes"`
	Skipped int    `json:"skipped"` // e.g. a .gorvix.log entry at the root
}

// CompressResult reports the archive a compress created.
type CompressResult struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Entries int    `json:"entries"`
	Skipped int    `json:"skipped"` // symlinks and special files
}

// IsArchiveName reports whether name looks like an archive the file
// manager can extract.
func IsArchiveName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".zip") ||
		strings.HasSuffix(lower, ".tar.gz") ||
		strings.HasSuffix(lower, ".tgz")
}

// archiveEntry is one validated entry ready to write.
type archiveEntry struct {
	name  string // clean slash path relative to the destination
	isDir bool
	mode  fs.FileMode
	size  int64
}

// validateEntryName checks one archive entry name and returns its clean
// relative slash form. Absolute paths, drive letters, backslashes and
// ".." traversal are all rejected (zip-slip).
func validateEntryName(name string) (string, error) {
	reject := func(reason string) (string, error) {
		return "", fmt.Errorf("%w: entri %q %s", ErrInvalidArchive, name, reason)
	}
	if name == "" || strings.Contains(name, "\\") || strings.ContainsRune(name, 0) {
		return reject("namanya tidak valid")
	}
	if path.IsAbs(name) || (len(name) >= 2 && name[1] == ':' &&
		(name[0] >= 'a' && name[0] <= 'z' || name[0] >= 'A' && name[0] <= 'Z')) {
		return reject("path-nya absolut")
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return reject("mengandung traversal ..")
		}
	}
	clean := path.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return reject("keluar dari folder tujuan")
	}
	return clean, nil
}

// checkExtractTargets makes sure writing entries into destAbs cannot
// escape through an existing symlink or clobber a mismatched type
// (file over folder or the reverse). Existing regular files may be
// overwritten; the UI confirms that with the user first.
func checkExtractTargets(destAbs string, entries []archiveEntry) error {
	for _, e := range entries {
		if e.name == "." {
			continue
		}
		// Walk every component below the destination: a symlink in the
		// way could redirect the write elsewhere in the workdir.
		parts := strings.Split(e.name, "/")
		probe := destAbs
		for i, part := range parts {
			probe = filepath.Join(probe, part)
			info, err := os.Lstat(probe)
			if err != nil {
				break // does not exist yet, deeper parts cannot either
			}
			if info.Mode()&fs.ModeSymlink != 0 {
				return fmt.Errorf("%w: %q adalah symlink, extract dibatalkan", ErrInvalidArchive, e.name)
			}
			last := i == len(parts)-1
			if !last && !info.IsDir() {
				return fmt.Errorf("%w: %q menghalangi folder tujuan extract", ErrInvalidArchive, e.name)
			}
			if last && info.IsDir() != e.isDir {
				return fmt.Errorf("%w: %q sudah ada sebagai %s", ErrInvalidArchive, e.name,
					map[bool]string{true: "folder", false: "file"}[info.IsDir()])
			}
		}
	}
	return nil
}

// Extract unpacks a .zip or .tar.gz/.tgz archive inside the workdir.
// dest is the destination folder ("" or omitted = the folder the
// archive sits in); it must already exist. Every entry is validated
// before anything is written, so a hostile archive changes nothing.
func (m *Manager) Extract(p, dest string) (ExtractResult, error) {
	rel, abs, err := m.resolve(p)
	if err != nil {
		return ExtractResult{}, err
	}
	if rel == "" {
		return ExtractResult{}, ErrInvalidPath
	}
	if !IsArchiveName(rel) {
		return ExtractResult{}, fmt.Errorf("%w: hanya .zip, .tar.gz, dan .tgz yang bisa di-extract", ErrInvalidArchive)
	}
	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return ExtractResult{}, ErrNotFound
		}
		return ExtractResult{}, err
	}
	if info.IsDir() {
		return ExtractResult{}, ErrIsDir
	}
	destRel := dest
	if strings.TrimSpace(dest) == "" {
		destRel = path.Dir(rel)
		if destRel == "." {
			destRel = ""
		}
	}
	destRel, destAbs, err := m.resolve(destRel)
	if err != nil {
		return ExtractResult{}, err
	}
	if info, err := os.Stat(destAbs); err != nil || !info.IsDir() {
		return ExtractResult{}, ErrNotFound
	}
	lower := strings.ToLower(rel)
	if strings.HasSuffix(lower, ".zip") {
		return m.extractZip(abs, destRel, destAbs)
	}
	return m.extractTarGz(abs, destRel, destAbs)
}

// planEntries validates raw entries (duplicates, count, total size)
// and drops the protected log entry when it would land at the root.
func planEntries(raw []archiveEntry, destRel string) (entries []archiveEntry, skipped int, total int64, err error) {
	if len(raw) > MaxArchiveEntries {
		return nil, 0, 0, fmt.Errorf("%w: arsip berisi lebih dari %d entri", ErrTooLarge, MaxArchiveEntries)
	}
	seen := map[string]bool{}
	for _, e := range raw {
		if e.name == "." {
			continue
		}
		if destRel == "" && e.name == ProtectedName {
			skipped++
			continue
		}
		if seen[e.name] {
			return nil, 0, 0, fmt.Errorf("%w: entri %q duplikat", ErrInvalidArchive, e.name)
		}
		seen[e.name] = true
		if e.size < 0 {
			return nil, 0, 0, fmt.Errorf("%w: ukuran entri %q tidak valid", ErrInvalidArchive, e.name)
		}
		total += e.size
		if total > MaxExtractBytes {
			return nil, 0, 0, fmt.Errorf("%w: isi arsip lebih dari %d GB setelah di-extract", ErrTooLarge, MaxExtractBytes>>30)
		}
		entries = append(entries, e)
	}
	return entries, skipped, total, nil
}

// writeEntry writes one extracted file or folder under destAbs.
func writeEntry(destAbs string, e archiveEntry, r io.Reader) (int64, error) {
	target := filepath.Join(destAbs, filepath.FromSlash(e.name))
	if target != destAbs && !strings.HasPrefix(target, destAbs+string(filepath.Separator)) {
		return 0, fmt.Errorf("%w: entri %q keluar dari folder tujuan", ErrInvalidArchive, e.name)
	}
	mode := e.mode.Perm()
	if e.isDir {
		if mode == 0 {
			mode = 0o755
		}
		return 0, os.MkdirAll(target, mode)
	}
	if mode == 0 {
		mode = 0o644
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, err
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return 0, err
	}
	written, copyErr := io.Copy(out, io.LimitReader(r, MaxExtractBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		return written, fmt.Errorf("%w: gagal membaca entri %q (%v)", ErrInvalidArchive, e.name, copyErr)
	}
	if closeErr != nil {
		return written, closeErr
	}
	if written > MaxExtractBytes {
		return written, ErrTooLarge
	}
	_ = os.Chmod(target, mode)
	return written, nil
}

func (m *Manager) extractZip(abs, destRel, destAbs string) (ExtractResult, error) {
	reader, err := zip.OpenReader(abs)
	if err != nil {
		return ExtractResult{}, fmt.Errorf("%w: bukan file zip yang valid", ErrInvalidArchive)
	}
	defer reader.Close()

	var raw []archiveEntry
	byName := map[string]*zip.File{}
	for _, f := range reader.File {
		clean, err := validateEntryName(f.Name)
		if err != nil {
			return ExtractResult{}, err
		}
		mode := f.Mode()
		isDir := strings.HasSuffix(f.Name, "/") || mode.IsDir()
		switch {
		case mode&fs.ModeSymlink != 0:
			return ExtractResult{}, fmt.Errorf("%w: entri %q adalah symlink, tidak diizinkan", ErrInvalidArchive, f.Name)
		case !isDir && !mode.IsRegular():
			return ExtractResult{}, fmt.Errorf("%w: entri %q bukan file atau folder biasa", ErrInvalidArchive, f.Name)
		}
		size := int64(0)
		if !isDir {
			if f.UncompressedSize64 > MaxExtractBytes {
				return ExtractResult{}, fmt.Errorf("%w: isi arsip lebih dari %d GB setelah di-extract", ErrTooLarge, MaxExtractBytes>>30)
			}
			size = int64(f.UncompressedSize64)
		}
		raw = append(raw, archiveEntry{name: clean, isDir: isDir, mode: mode, size: size})
		byName[clean] = f
	}
	entries, skipped, _, err := planEntries(raw, destRel)
	if err != nil {
		return ExtractResult{}, err
	}
	if err := checkExtractTargets(destAbs, entries); err != nil {
		return ExtractResult{}, err
	}

	result := ExtractResult{Path: destRel, Skipped: skipped}
	for _, e := range entries {
		if e.isDir {
			if _, err := writeEntry(destAbs, e, nil); err != nil {
				return result, err
			}
			result.Entries++
			continue
		}
		rc, err := byName[e.name].Open()
		if err != nil {
			return result, fmt.Errorf("%w: gagal membuka entri %q", ErrInvalidArchive, e.name)
		}
		written, err := writeEntry(destAbs, e, rc)
		rc.Close()
		if err != nil {
			return result, err
		}
		result.Entries++
		result.Bytes += written
	}
	return result, nil
}

// scanTarGz validates every entry of a tar.gz without writing, so a
// hostile archive is rejected before anything touches disk.
func scanTarGz(abs string) ([]archiveEntry, error) {
	f, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%w: bukan file tar.gz yang valid", ErrInvalidArchive)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var raw []archiveEntry
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return raw, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%w: arsip rusak (%v)", ErrInvalidArchive, err)
		}
		clean, err := validateEntryName(header.Name)
		if err != nil {
			return nil, err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			raw = append(raw, archiveEntry{name: clean, isDir: true, mode: fs.FileMode(header.Mode)})
		case tar.TypeReg, tar.TypeRegA:
			raw = append(raw, archiveEntry{name: clean, mode: fs.FileMode(header.Mode), size: header.Size})
		case tar.TypeSymlink, tar.TypeLink:
			return nil, fmt.Errorf("%w: entri %q adalah symlink/hardlink, tidak diizinkan", ErrInvalidArchive, header.Name)
		default:
			return nil, fmt.Errorf("%w: entri %q bukan file atau folder biasa", ErrInvalidArchive, header.Name)
		}
		if len(raw) > MaxArchiveEntries {
			return nil, fmt.Errorf("%w: arsip berisi lebih dari %d entri", ErrTooLarge, MaxArchiveEntries)
		}
	}
}

func (m *Manager) extractTarGz(abs, destRel, destAbs string) (ExtractResult, error) {
	raw, err := scanTarGz(abs)
	if err != nil {
		return ExtractResult{}, err
	}
	entries, skipped, _, err := planEntries(raw, destRel)
	if err != nil {
		return ExtractResult{}, err
	}
	if err := checkExtractTargets(destAbs, entries); err != nil {
		return ExtractResult{}, err
	}
	allowed := map[string]archiveEntry{}
	for _, e := range entries {
		allowed[e.name] = e
	}

	f, err := os.Open(abs)
	if err != nil {
		return ExtractResult{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return ExtractResult{}, fmt.Errorf("%w: bukan file tar.gz yang valid", ErrInvalidArchive)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	result := ExtractResult{Path: destRel, Skipped: skipped}
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return result, nil
		}
		if err != nil {
			return result, fmt.Errorf("%w: arsip rusak (%v)", ErrInvalidArchive, err)
		}
		clean, err := validateEntryName(header.Name)
		if err != nil {
			return result, err
		}
		e, ok := allowed[clean]
		if !ok {
			continue // skipped entry, e.g. the protected log
		}
		written, err := writeEntry(destAbs, e, tr)
		if err != nil {
			return result, err
		}
		result.Entries++
		result.Bytes += written
	}
}

// Compress zips one file or folder into a new .zip beside it, named
// "<name>.zip" with an automatic " (1)", " (2)", ... suffix when that
// name is taken, so an existing archive is never overwritten. Symlinks
// and special files inside a folder are skipped, never followed.
func (m *Manager) Compress(p string) (CompressResult, error) {
	rel, abs, err := m.resolve(p)
	if err != nil {
		return CompressResult{}, err
	}
	if rel == "" {
		return CompressResult{}, ErrInvalidPath
	}
	info, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return CompressResult{}, ErrNotFound
		}
		return CompressResult{}, err
	}
	if info.Mode()&fs.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
		return CompressResult{}, fmt.Errorf("%w: hanya file atau folder biasa yang bisa di-compress", ErrInvalidArchive)
	}

	parentRel := path.Dir(rel)
	if parentRel == "." {
		parentRel = ""
	}
	parentAbs := filepath.Dir(abs)
	base := path.Base(rel)

	var out *os.File
	var outName string
	for i := 0; ; i++ {
		outName = base + ".zip"
		if i > 0 {
			outName = fmt.Sprintf("%s (%d).zip", base, i)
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
		written, err := io.Copy(w, io.LimitReader(f, fi.Size()+1))
		if err != nil {
			return err
		}
		_ = written
		return nil
	}

	if !info.IsDir() {
		total = info.Size()
		if total > MaxCompressBytes {
			return fail(fmt.Errorf("%w: file lebih dari %d GB, terlalu besar untuk di-compress", ErrTooLarge, MaxCompressBytes>>30))
		}
		if err := addFile(base, abs, info); err != nil {
			return fail(err)
		}
		result.Entries = 1
	} else {
		walkErr := filepath.WalkDir(abs, func(current string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			relToSource, err := filepath.Rel(abs, current)
			if err != nil {
				return err
			}
			name := base
			if relToSource != "." {
				name = base + "/" + filepath.ToSlash(relToSource)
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
			case d.IsDir():
				if result.Entries >= MaxArchiveEntries {
					return fmt.Errorf("%w: folder berisi lebih dari %d entri", ErrTooLarge, MaxArchiveEntries)
				}
				header, err := zip.FileInfoHeader(fi)
				if err != nil {
					return err
				}
				header.Name = name + "/"
				if _, err := zw.CreateHeader(header); err != nil {
					return err
				}
				result.Entries++
				return nil
			case fi.Mode().IsRegular():
				if result.Entries >= MaxArchiveEntries {
					return fmt.Errorf("%w: folder berisi lebih dari %d entri", ErrTooLarge, MaxArchiveEntries)
				}
				total += fi.Size()
				if total > MaxCompressBytes {
					return fmt.Errorf("%w: isi folder lebih dari %d GB, terlalu besar untuk di-compress", ErrTooLarge, MaxCompressBytes>>30)
				}
				if err := addFile(name, current, fi); err != nil {
					return err
				}
				result.Entries++
				return nil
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
