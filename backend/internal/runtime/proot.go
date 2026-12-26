package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jochris/gorvix/backend/internal/runuser"
)

var prootLookPath = exec.LookPath

func prootBinary() (string, bool) {
	if !runuser.PanelIsRoot() {
		return "", false
	}
	path, err := prootLookPath("proot")
	if err != nil || path == "" {
		return "", false
	}
	return path, true
}

func jailRoot(spec Spec) string {
	abs, err := filepath.Abs(spec.Workdir)
	if err != nil {
		abs = filepath.Clean(spec.Workdir)
	}
	id := spec.ID
	if id == "" {
		id = filepath.Base(abs)
	}
	id = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, id)
	return filepath.Join(filepath.Dir(abs), ".gorvix-jail", id)
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func prepareJail(spec Spec) (string, error) {
	root := jailRoot(spec)
	for _, dir := range []string{
		"home", "tmp", "dev", "dev/pts", "proc", "sys", "etc", "root",
		"usr", "bin", "sbin", "lib", "lib64", "var/tmp",
	} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			return "", fmt.Errorf("runtime: create jail dir: %w", err)
		}
	}
	identity := runuser.Nobody()
	passwd := fmt.Sprintf("root:x:0:0:root:/root:/bin/sh\n%s:x:%d:%d:%s:/home/server:/bin/sh\n",
		identity.Username, identity.UID, identity.GID, identity.Username)
	group := fmt.Sprintf("root:x:0:\n%s:x:%d:\n", identity.Username, identity.GID)
	if err := os.WriteFile(filepath.Join(root, "etc", "passwd"), []byte(passwd), 0o644); err != nil {
		return "", fmt.Errorf("runtime: write jail passwd: %w", err)
	}
	if err := os.WriteFile(filepath.Join(root, "etc", "group"), []byte(group), 0o644); err != nil {
		return "", fmt.Errorf("runtime: write jail group: %w", err)
	}
	return root, nil
}

func jailBinds(spec Spec) []string {
	binds := []string{}
	add := func(host, guest string) {
		if pathExists(host) {
			binds = append(binds, "-b", host+":"+guest)
		}
	}
	for _, dir := range []string{"/usr", "/bin", "/sbin", "/lib", "/lib64"} {
		add(dir, dir)
	}
	for _, path := range []string{
		"/etc/resolv.conf", "/etc/hosts", "/etc/localtime", "/etc/nsswitch.conf",
		"/etc/ssl", "/etc/ca-certificates", "/etc/pki",
	} {
		add(path, path)
	}
	for _, dev := range []string{
		"/dev/null", "/dev/zero", "/dev/full", "/dev/random", "/dev/urandom", "/dev/tty", "/dev/pts",
	} {
		add(dev, dev)
	}
	for _, path := range []string{
		"/proc/cpuinfo", "/proc/meminfo", "/proc/version", "/proc/uptime",
		"/proc/stat", "/proc/loadavg", "/proc/filesystems",
		"/sys/devices/system/cpu",
	} {
		guest := path
		if strings.HasPrefix(path, "/sys/") {
			guest = path
		}
		add(path, guest)
	}
	abs, err := filepath.Abs(spec.Workdir)
	if err != nil {
		abs = filepath.Clean(spec.Workdir)
	}
	binds = append(binds,
		"-b", abs+":/home/server",
		"-b", filepath.Join(abs, ".gorvix-tmp")+":/tmp",
		"-b", "/dev/null:/home/server/.gorvix.log",
	)
	return binds
}

func prootArgs(spec Spec, root string) []string {
	identity := runuser.Nobody()
	args := []string{
		"-r", root,
		"-i", fmt.Sprintf("%d:%d", identity.UID, identity.GID),
		"-w", "/home/server",
	}
	args = append(args, jailBinds(spec)...)
	return args
}

func isProotProcess(spec Spec, pid int) bool {
	raw, err := os.ReadFile(filepath.Join("/proc", fmt.Sprint(pid), "cmdline"))
	if err != nil {
		return false
	}
	parts := strings.Split(strings.Trim(string(raw), "\x00"), "\x00")
	if len(parts) == 0 || filepath.Base(parts[0]) != "proot" {
		return false
	}
	joined := strings.Join(parts, " ")
	return strings.Contains(joined, jailRoot(spec)) &&
		strings.Contains(joined, "gorvix-server-"+spec.ID)
}
