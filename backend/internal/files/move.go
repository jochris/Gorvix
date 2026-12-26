package files

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type MoveResult struct {
	Moved       int      `json:"moved"`
	Destination string   `json:"destination"`
	Paths       []string `json:"paths"`
}

type moveSource struct {
	rel       string
	abs       string
	base      string
	targetRel string
	targetAbs string
	isDir     bool
}

func resolveDestination(currentDir, destination string) (string, error) {
	destination = strings.TrimSpace(destination)
	if destination == "" || strings.ContainsRune(destination, 0) || strings.Contains(destination, "\\") {
		return "", ErrInvalidPath
	}
	var stack []string
	if strings.HasPrefix(destination, "/") {
		stack = []string{}
	} else {
		current, err := cleanRel(currentDir)
		if err != nil {
			return "", err
		}
		if current != "" {
			stack = strings.Split(current, "/")
		}
	}
	for _, segment := range strings.Split(destination, "/") {
		switch segment {
		case "", ".":
		case "..":
			if len(stack) == 0 {
				return "", fmt.Errorf("%w: folder tujuan di luar root server", ErrInvalidPath)
			}
			stack = stack[:len(stack)-1]
		default:
			if err := validateName(segment); err != nil {
				return "", err
			}
			stack = append(stack, segment)
		}
	}
	return strings.Join(stack, "/"), nil
}

func (m *Manager) MoveMany(paths []string, currentDir, destination string) (MoveResult, error) {
	if len(paths) == 0 {
		return MoveResult{}, ErrInvalidPath
	}
	if len(paths) > MaxArchiveEntries {
		return MoveResult{}, fmt.Errorf("%w: terlalu banyak item dipilih", ErrTooLarge)
	}
	currentRel, currentAbs, err := m.resolve(currentDir)
	if err != nil {
		return MoveResult{}, err
	}
	if info, err := os.Stat(currentAbs); err != nil || !info.IsDir() {
		return MoveResult{}, ErrNotFound
	}
	destRel, err := resolveDestination(currentRel, destination)
	if err != nil {
		return MoveResult{}, err
	}
	_, destAbs, err := m.resolve(destRel)
	if err != nil {
		return MoveResult{}, err
	}
	destInfo, err := os.Stat(destAbs)
	if err != nil {
		if os.IsNotExist(err) {
			return MoveResult{}, fmt.Errorf("%w: folder tujuan tidak ditemukan", ErrNotFound)
		}
		return MoveResult{}, err
	}
	if !destInfo.IsDir() {
		return MoveResult{}, fmt.Errorf("%w: tujuan harus folder", ErrNotDir)
	}
	destCanonical, err := filepath.EvalSymlinks(destAbs)
	if err != nil {
		return MoveResult{}, ErrInvalidPath
	}

	sources := make([]moveSource, 0, len(paths))
	seenSources := map[string]bool{}
	seenTargets := map[string]bool{}
	for _, p := range paths {
		rel, abs, err := m.resolve(p)
		if err != nil {
			return MoveResult{}, err
		}
		if rel == "" {
			return MoveResult{}, ErrInvalidPath
		}
		if seenSources[rel] {
			return MoveResult{}, fmt.Errorf("%w: %q dipilih dua kali", ErrInvalidPath, path.Base(rel))
		}
		seenSources[rel] = true
		info, err := os.Lstat(abs)
		if err != nil {
			if os.IsNotExist(err) {
				return MoveResult{}, ErrNotFound
			}
			return MoveResult{}, err
		}
		base := path.Base(rel)
		if err := validateName(base); err != nil {
			return MoveResult{}, err
		}
		targetRel := base
		if destRel != "" {
			targetRel = destRel + "/" + base
		}
		if isProtected(targetRel) {
			return MoveResult{}, ErrProtected
		}
		if seenTargets[targetRel] {
			return MoveResult{}, fmt.Errorf("%w: %q bentrok dengan item lain yang dipilih", ErrExists, base)
		}
		seenTargets[targetRel] = true
		if destRel == rel || strings.HasPrefix(destRel, rel+"/") {
			return MoveResult{}, fmt.Errorf("%w: folder tidak bisa dipindah ke dalam dirinya sendiri", ErrInvalidPath)
		}
		if info.IsDir() {
			sourceCanonical, err := filepath.EvalSymlinks(abs)
			if err != nil {
				return MoveResult{}, ErrInvalidPath
			}
			if destCanonical == sourceCanonical || inside(sourceCanonical, destCanonical) {
				return MoveResult{}, fmt.Errorf("%w: folder tidak bisa dipindah ke dalam dirinya sendiri", ErrInvalidPath)
			}
		}
		targetAbs := filepath.Join(destAbs, base)
		if targetRel == rel {
			return MoveResult{}, fmt.Errorf("%w: %q sudah ada di folder tujuan", ErrExists, base)
		}
		if _, err := os.Lstat(targetAbs); err == nil {
			return MoveResult{}, fmt.Errorf("%w: %q sudah ada di folder tujuan", ErrExists, base)
		} else if !os.IsNotExist(err) {
			return MoveResult{}, err
		}
		sources = append(sources, moveSource{
			rel: rel, abs: abs, base: base, targetRel: targetRel, targetAbs: targetAbs, isDir: info.IsDir(),
		})
	}
	for i, source := range sources {
		for j, other := range sources {
			if i == j {
				continue
			}
			if strings.HasPrefix(other.rel, source.rel+"/") {
				return MoveResult{}, fmt.Errorf("%w: folder dan isinya tidak bisa dipindah bersamaan", ErrInvalidPath)
			}
			if source.targetRel == other.rel {
				return MoveResult{}, fmt.Errorf("%w: %q bentrok dengan item lain yang dipilih", ErrExists, source.base)
			}
		}
	}

	moved := make([]moveSource, 0, len(sources))
	for _, source := range sources {
		if err := os.Rename(source.abs, source.targetAbs); err != nil {
			for i := len(moved) - 1; i >= 0; i-- {
				_ = os.Rename(moved[i].targetAbs, moved[i].abs)
			}
			return MoveResult{}, err
		}
		moved = append(moved, source)
	}
	result := MoveResult{Moved: len(moved), Destination: destRel, Paths: make([]string, 0, len(moved))}
	for _, source := range moved {
		result.Paths = append(result.Paths, source.targetRel)
	}
	return result, nil
}
