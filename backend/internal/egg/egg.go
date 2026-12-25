// Package egg discovers eggs (runtime images) from the images directory.
//
// An egg is a subfolder of the images directory that contains a Dockerfile;
// the egg name is the folder name (e.g. images/nodejs/Dockerfile -> "nodejs").
package egg

import (
	"os"
	"path/filepath"
	"sort"
)

// Egg is a single runtime image definition.
type Egg struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// List returns the eggs found in dir, sorted by name.
// A missing directory yields an empty list, not an error.
func List(dir string) ([]Egg, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Egg{}, nil
		}
		return nil, err
	}

	eggs := []Egg{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := os.Stat(filepath.Join(path, "Dockerfile"))
		if err != nil || info.IsDir() {
			continue
		}
		eggs = append(eggs, Egg{Name: entry.Name(), Path: path})
	}
	sort.Slice(eggs, func(i, j int) bool { return eggs[i].Name < eggs[j].Name })
	return eggs, nil
}
