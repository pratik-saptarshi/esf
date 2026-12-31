package podman

// Descriptor-anchored rootfs file access (esf#21).
//
// resolveInRootfs validates a sandbox path and returns a bare host
// path string; callers that then use the string in separate syscalls
// (MkdirAll, Lstat, os.WriteFile, os.Open) leave a check/use window in
// which a symlink swap inside the sandbox-mutable rootfs redirects
// the host operation outside the rootfs. The walkers here close that
// window by construction: the rootfs directory is opened once, every
// component is examined with Fstatat(AT_SYMLINK_NOFOLLOW) relative to
// the held directory descriptor, directories are entered through
// Openat descriptors, and the final component is opened with
// O_NOFOLLOW and type-checked with Fstat before any data moves. A
// swap after any step can only rename the tree around the held
// descriptors — it cannot redirect them.
//
// The walk reproduces resolveInRootfs's semantics exactly: the
// 16-hop symlink budget, absolute symlink targets reinterpreted as
// rootfs-relative (usrmerge), relative targets re-walked from the
// rootfs against the link's parent, and rejection of ".." escapes.
// resolveInRootfs itself is unchanged: extractRootfs and the
// exit-file/passwd readers keep their record-as-they-go pattern,
// which is outside esf#21's surface.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// errNotRegularFile marks a walk that reached a final component which
// exists but is not a regular file. Callers translate it into their
// own "not a regular file" error shape.
var errNotRegularFile = errors.New("not a regular file")

// errCreateParentDir marks a failure to create a missing parent
// directory on the create walk. Callers translate it into their own
// "create parent directory" error shape.
var errCreateParentDir = errors.New("create parent directory")

type rootfsWalkMode int

const (
	walkOpenFile   rootfsWalkMode = iota // final: existing regular file, opened read-only
	walkCreateFile                       // final: regular file, created if missing; missing parents created
	walkOpenDir                          // final: existing directory, opened
)

// openFileInRootfs opens the existing regular file at path inside
// rootfs through the anchored walk.
func openFileInRootfs(rootfs, path string) (*os.File, error) {
	f, _, err := walkRootfs(rootfs, path, walkOpenFile)
	return f, err
}

// openDirInRootfs opens the existing directory at path inside rootfs
// through the anchored walk.
func openDirInRootfs(rootfs, path string) (*os.File, error) {
	f, _, err := walkRootfs(rootfs, path, walkOpenDir)
	return f, err
}

// createFileInRootfs opens the regular file at path inside rootfs
// through the anchored walk, creating missing parent directories and
// the file itself when they do not exist. It returns the opened file
// and the directories the walk created (still open, for ownership
// fixups); the caller closes all of them.
func createFileInRootfs(rootfs, path string) (*os.File, []*os.File, error) {
	return walkRootfs(rootfs, path, walkCreateFile)
}

func walkRootfs(rootfs, path string, mode rootfsWalkMode) (*os.File, []*os.File, error) {
	if !filepath.IsAbs(path) {
		return nil, nil, fmt.Errorf("%w: sandbox path %q must be absolute", ErrInvalidSpec, path)
	}
	root, err := openDirPath(rootfs)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	cur, err := dupDir(root)
	if err != nil {
		return nil, nil, err
	}
	var created []*os.File
	fail := func(err error) (*os.File, []*os.File, error) {
		cur.Close()
		for _, d := range created {
			d.Close()
		}
		return nil, nil, err
	}

	var rel []string // logical components of cur below the rootfs
	hops := 0
	queue := splitPathComps(strings.TrimPrefix(filepath.Clean(path), "/"))
	for len(queue) > 0 {
		head := queue[0]
		last := len(queue) == 1
		if head == ".." {
			return fail(fmt.Errorf("%w: sandbox path %q escapes the rootfs", ErrInvalidSpec, path))
		}
		if head == "." {
			queue = queue[1:]
			continue
		}
		var st unix.Stat_t
		err := unix.Fstatat(int(cur.Fd()), head, &st, unix.AT_SYMLINK_NOFOLLOW)
		if errors.Is(err, unix.ENOENT) {
			if mode != walkCreateFile {
				return fail(&os.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist})
			}
			if last {
				f, err := openatCreateFile(cur, head)
				if err != nil {
					return fail(err)
				}
				return f, created, nil
			}
			// Missing parent on the create path: it cannot be a
			// symlink (it does not exist), so create it on the held
			// descriptor and enter it. If a swap plants a symlink at
			// the name first, Mkdirat reports EEXIST and the
			// O_NOFOLLOW directory open below fails — no escape.
			if err := unix.Mkdirat(int(cur.Fd()), head, 0o755); err != nil && !errors.Is(err, unix.EEXIST) {
				return fail(fmt.Errorf("%w: %w", errCreateParentDir, err))
			}
			nf, err := openatDir(cur, head)
			if err != nil {
				return fail(fmt.Errorf("%w: %w", errCreateParentDir, err))
			}
			dup, err := dupDir(nf)
			if err != nil {
				nf.Close()
				return fail(err)
			}
			created = append(created, dup)
			cur.Close()
			cur = nf
			rel = append(rel, head)
			queue = queue[1:]
			continue
		}
		if err != nil {
			return fail(fmt.Errorf("stat sandbox path %q: %w", path, err))
		}
		switch st.Mode & unix.S_IFMT {
		case unix.S_IFLNK:
			hops++
			if hops > 16 {
				return fail(fmt.Errorf("%w: sandbox path %q has too many symlink hops", ErrInvalidSpec, path))
			}
			target, err := readlinkat(cur, head)
			if err != nil {
				return fail(fmt.Errorf("read sandbox symlink %q: %w", path, err))
			}
			queue = queue[1:]
			if filepath.IsAbs(target) {
				// Absolute targets restart at the rootfs, matching
				// how the kernel resolves them under --rootfs.
				nc, err := dupDir(root)
				if err != nil {
					return fail(err)
				}
				cur.Close()
				cur = nc
				rel = nil
				queue = append(splitPathComps(strings.TrimPrefix(filepath.Clean(target), "/")), queue...)
			} else {
				// Relative targets resolve against the link's parent
				// directory; re-walk the joined path from the rootfs
				// so intermediate components are examined too.
				joined := filepath.Join(append(append([]string{}, rel...), target)...)
				if joined == ".." || strings.HasPrefix(joined, ".."+string(os.PathSeparator)) {
					return fail(fmt.Errorf("%w: sandbox path %q escapes the rootfs via symlink", ErrInvalidSpec, path))
				}
				nc, err := dupDir(root)
				if err != nil {
					return fail(err)
				}
				cur.Close()
				cur = nc
				rel = nil
				if joined != "." {
					queue = append(splitPathComps(joined), queue...)
				}
			}
		case unix.S_IFDIR:
			if last && mode == walkOpenDir {
				nf, err := openatDir(cur, head)
				if err != nil {
					return fail(err)
				}
				cur.Close()
				return nf, created, nil
			}
			if last {
				return fail(errNotRegularFile)
			}
			nf, err := openatDir(cur, head)
			if err != nil {
				return fail(err)
			}
			cur.Close()
			cur = nf
			rel = append(rel, head)
			queue = queue[1:]
		case unix.S_IFREG:
			if !last {
				return fail(fmt.Errorf("stat sandbox path %q: %w", path, unix.ENOTDIR))
			}
			if mode == walkOpenDir {
				return fail(errNotRegularFile)
			}
			flags := unix.O_RDONLY
			if mode == walkCreateFile {
				flags = unix.O_WRONLY | unix.O_TRUNC
			}
			fd, err := unix.Openat(int(cur.Fd()), head, flags|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			if err != nil {
				return fail(err)
			}
			f := os.NewFile(uintptr(fd), head)
			var fst unix.Stat_t
			if err := unix.Fstat(fd, &fst); err != nil {
				f.Close()
				return fail(err)
			}
			if fst.Mode&unix.S_IFMT != unix.S_IFREG {
				f.Close()
				return fail(errNotRegularFile)
			}
			cur.Close()
			return f, created, nil
		default:
			// FIFOs, devices, sockets: never opened (an open could
			// block); as a final component they are not regular
			// files, and as an intermediate they cannot be traversed.
			if last && mode != walkOpenDir {
				return fail(errNotRegularFile)
			}
			return fail(fmt.Errorf("stat sandbox path %q: %w", path, unix.ENOTDIR))
		}
	}
	// The queue is exhausted: cur itself is the target (path "/" or a
	// path fully consumed by symlink restarts landing on the rootfs).
	if mode == walkOpenDir {
		return cur, created, nil
	}
	return fail(errNotRegularFile)
}

// openDirPath opens a host directory path read-only.
func openDirPath(path string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

// openatDir opens the named directory inside dir without following a
// symlink planted at the name.
func openatDir(dir *os.File, name string) (*os.File, error) {
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

// dupDir duplicates a directory descriptor with close-on-exec set.
func dupDir(dir *os.File) (*os.File, error) {
	nfd, err := unix.FcntlInt(dir.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(nfd), dir.Name()), nil
}

// openatCreateFile creates (or truncates) the named regular file
// inside dir. O_NOFOLLOW makes a symlink planted at the name fail
// with ELOOP instead of redirecting the write.
func openatCreateFile(dir *os.File, name string) (*os.File, error) {
	fd, err := unix.Openat(int(dir.Fd()), name,
		unix.O_WRONLY|unix.O_CREAT|unix.O_TRUNC|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o644)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), name)
	var fst unix.Stat_t
	if err := unix.Fstat(fd, &fst); err != nil {
		f.Close()
		return nil, err
	}
	if fst.Mode&unix.S_IFMT != unix.S_IFREG {
		f.Close()
		return nil, errNotRegularFile
	}
	return f, nil
}

// createFileInDir creates (or truncates) the named regular file in an
// already-held directory — the final step of WriteFile when the
// parent was opened before a swap.
func createFileInDir(dir *os.File, name string) (*os.File, error) {
	if name == "" || strings.Contains(name, "/") {
		return nil, fmt.Errorf("%w: file name %q must be a single component", ErrInvalidSpec, name)
	}
	return openatCreateFile(dir, name)
}

func readlinkat(dir *os.File, name string) (string, error) {
	buf := make([]byte, 4096)
	n, err := unix.Readlinkat(int(dir.Fd()), name, buf)
	if err != nil {
		return "", err
	}
	if n == len(buf) {
		return "", fmt.Errorf("symlink target too long at %q", name)
	}
	return string(buf[:n]), nil
}

func splitPathComps(path string) []string {
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}
