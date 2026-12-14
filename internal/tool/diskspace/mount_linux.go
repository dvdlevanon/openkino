package diskspace

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// mountOf finds the mount holding abs in /proc/self/mountinfo: the longest
// mount point that contains it.
func mountOf(abs string) (Filesystem, error) {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return Filesystem{}, err
	}
	defer f.Close()
	var best Filesystem
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		m, ok := parseMountinfo(sc.Text())
		if !ok || !within(abs, m.MountPoint) || len(m.MountPoint) < len(best.MountPoint) {
			continue
		}
		best = m
	}
	if err := sc.Err(); err != nil {
		return Filesystem{}, err
	}
	if best.MountPoint == "" {
		return Filesystem{}, fmt.Errorf("no mount holds %s", abs)
	}
	return best, nil
}

// mounts lists every mount in /proc/self/mountinfo.
func mounts() ([]Filesystem, error) {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Filesystem
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if m, ok := parseMountinfo(sc.Text()); ok {
			out = append(out, m)
		}
	}
	return out, sc.Err()
}

// parseMountinfo reads one mountinfo line:
// "36 35 98:0 /mnt1 /mnt/parent rw,noatime master:1 - ext3 /dev/root rw".
func parseMountinfo(line string) (Filesystem, bool) {
	before, after, ok := strings.Cut(line, " - ")
	if !ok {
		return Filesystem{}, false
	}
	f := strings.Fields(before)
	g := strings.Fields(after)
	if len(f) < 5 || len(g) < 2 {
		return Filesystem{}, false
	}
	return Filesystem{Device: f[2], MountPoint: unescape(f[4]), Type: g[0], Source: unescape(g[1])}, true
}

// unescape undoes mountinfo's octal escapes ("\040" is a space).
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			var c byte
			if _, err := fmt.Sscanf(s[i+1:i+4], "%03o", &c); err == nil {
				b.WriteByte(c)
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func within(path, mount string) bool {
	return mount == "/" || path == mount || strings.HasPrefix(path, strings.TrimSuffix(mount, "/")+"/")
}
