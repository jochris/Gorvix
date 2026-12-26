package runuser

import (
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

type Identity struct {
	UID      int
	GID      int
	Username string
}

func PanelIsRoot() bool {
	return os.Geteuid() == 0
}

func Nobody() Identity {
	identity := Identity{UID: 65534, GID: 65534, Username: "nobody"}
	if found, err := user.Lookup("nobody"); err == nil {
		if uid, err := strconv.Atoi(found.Uid); err == nil && uid > 0 {
			identity.UID = uid
		}
		if gid, err := strconv.Atoi(found.Gid); err == nil && gid > 0 {
			identity.GID = gid
		}
		identity.Username = found.Username
	}
	return identity
}

func Credential() *syscall.Credential {
	identity := Nobody()
	return &syscall.Credential{
		Uid: uint32(identity.UID),
		Gid: uint32(identity.GID),
	}
}

func secureMode(info os.FileInfo) os.FileMode {
	mode := info.Mode().Perm()
	if info.IsDir() {
		return 0o700
	}
	mode &^= 0o077
	mode |= 0o600
	return mode
}

func PreparePath(path string) error {
	if !PanelIsRoot() {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	identity := Nobody()
	if err := os.Chown(path, identity.UID, identity.GID); err != nil {
		return err
	}
	return os.Chmod(path, secureMode(info))
}

func PrepareTree(root string) error {
	if !PanelIsRoot() {
		return nil
	}
	identity := Nobody()
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != root && entry.Name() == ".gorvix.log" &&
			filepath.Dir(path) == filepath.Clean(root) {
			if !entry.IsDir() {
				return os.Chmod(path, 0o600)
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		stat, _ := info.Sys().(*syscall.Stat_t)
		if stat == nil || int(stat.Uid) != identity.UID || int(stat.Gid) != identity.GID {
			if err := os.Chown(path, identity.UID, identity.GID); err != nil {
				return err
			}
		}
		if info.Mode().Perm() != secureMode(info) {
			if err := os.Chmod(path, secureMode(info)); err != nil {
				return err
			}
		}
		return nil
	})
}

var systemDirs = map[string]bool{
	"/": true, "/bin": true, "/boot": true, "/dev": true, "/etc": true,
	"/home": true, "/lib": true, "/lib64": true, "/opt": true,
	"/proc": true, "/run": true, "/sbin": true, "/srv": true,
	"/sys": true, "/tmp": true, "/usr": true, "/var": true,
	"/var/lib": true, "/var/tmp": true,
}

func PrepareAncestors(workdir string) error {
	if !PanelIsRoot() {
		return nil
	}
	abs, err := filepath.Abs(workdir)
	if err != nil {
		return err
	}
	for dir := filepath.Dir(abs); ; dir = filepath.Dir(dir) {
		if !systemDirs[dir] {
			info, err := os.Stat(dir)
			if err != nil {
				return err
			}
			mode := info.Mode().Perm()
			want := (mode &^ 0o007) | 0o001
			if mode != want {
				if err := os.Chmod(dir, want); err != nil {
					return err
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		if !strings.HasPrefix(dir, string(filepath.Separator)) {
			return nil
		}
	}
}

func ProcessUID(pid int) (int, bool) {
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "status"))
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "Uid:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			return 0, false
		}
		uid, err := strconv.Atoi(fields[2])
		return uid, err == nil
	}
	return 0, false
}
