package podman

// Tests for esf#21: WriteFile/ReadFile must not be redirectable
// outside the rootfs by a symlink swap between validation and use.

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// TestWriteFileConcurrentSwapNeverEscapes drives production WriteFile
// while a swapper goroutine continuously replaces a rootfs directory
// with a symlink to an outside directory (and back). No bytes may ever
// land outside the rootfs; every call either writes inside or errors.
// Three rounds of 500 iterations on fresh trees: the pre-fix race is
// probabilistic per round, the anchored write cannot escape in any
// round.
func TestWriteFileConcurrentSwapNeverEscapes(t *testing.T) {
	base := t.TempDir()
	rootfs := filepath.Join(base, "rootfs")
	work := filepath.Join(rootfs, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &podmanSandbox{rootfs: rootfs, id: "toctou"}

	// Positive control: clean-tree WriteFile/ReadFile round-trip.
	if err := s.WriteFile(context.Background(), "/work/ctrl.txt", []byte("inside")); err != nil {
		t.Fatalf("control WriteFile: %v", err)
	}
	data, err := s.ReadFile(context.Background(), "/work/ctrl.txt")
	if err != nil || string(data) != "inside" {
		t.Fatalf("control ReadFile = %q, %v", data, err)
	}

	// Negative control (separate tree): a pre-swapped relative symlink
	// escaping the rootfs is rejected.
	base2 := t.TempDir()
	rootfs2 := filepath.Join(base2, "rootfs")
	outside2 := filepath.Join(base2, "outside")
	if err := os.MkdirAll(rootfs2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../outside", filepath.Join(rootfs2, "work")); err != nil {
		t.Fatal(err)
	}
	s2 := &podmanSandbox{rootfs: rootfs2, id: "toctou-neg"}
	if err := s2.WriteFile(context.Background(), "/work/x.txt", []byte("nope")); err == nil {
		t.Fatal("negative control: WriteFile through a pre-swapped escape symlink succeeded, want error")
	}
	if _, err := os.Lstat(filepath.Join(outside2, "x.txt")); err == nil {
		t.Fatal("negative control: bytes landed outside the rootfs")
	}

	for round := 0; round < 3; round++ {
		if writeFileSwapRound(t) {
			t.Fatalf("escape observed in round %d: WriteFile landed bytes outside the rootfs under concurrent symlink swap", round)
		}
	}
}

// TestWriteFileSwapAfterOpenCannotEscape is the deterministic leg:
// once the parent directory is held through the anchored walk, a
// symlink swap of that directory cannot redirect a create through
// the held descriptor — the bytes land in the originally opened
// directory inode. Opening after a swap that escapes is a hard error.
func TestWriteFileSwapAfterOpenCannotEscape(t *testing.T) {
	base := t.TempDir()
	rootfs := filepath.Join(base, "rootfs")
	outside := filepath.Join(base, "outside")
	work := filepath.Join(rootfs, "work")
	stash := filepath.Join(rootfs, "work-stash")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}

	// Open the parent through the anchored walk, then swap it for a
	// symlink to the outside directory.
	dir, err := openDirInRootfs(rootfs, "/work")
	if err != nil {
		t.Fatalf("openDirInRootfs: %v", err)
	}
	defer dir.Close()
	if err := os.Rename(work, stash); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, work); err != nil {
		t.Fatal(err)
	}
	f, err := createFileInDir(dir, "out.txt")
	if err != nil {
		t.Fatalf("createFileInDir through held descriptor: %v", err)
	}
	if _, err := f.Write([]byte("anchored")); err != nil {
		t.Fatalf("write through held descriptor: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(outside, "out.txt")); err == nil {
		t.Fatal("escape: bytes landed in the outside directory after the swap")
	}
	data, err := os.ReadFile(filepath.Join(stash, "out.txt"))
	if err != nil || string(data) != "anchored" {
		t.Fatalf("originally opened directory holds %q, %v; want the anchored write", data, err)
	}

	// Opening after the swap: a relative symlink escaping the rootfs
	// is a hard error for both the directory walk and a create.
	base2 := t.TempDir()
	rootfs2 := filepath.Join(base2, "rootfs")
	outside2 := filepath.Join(base2, "outside")
	if err := os.MkdirAll(rootfs2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../outside", filepath.Join(rootfs2, "work")); err != nil {
		t.Fatal(err)
	}
	if _, err := openDirInRootfs(rootfs2, "/work"); err == nil {
		t.Fatal("openDirInRootfs through an escape symlink succeeded, want error")
	}
	if _, _, err := createFileInRootfs(rootfs2, "/work/out.txt"); err == nil {
		t.Fatal("createFileInRootfs through an escape symlink succeeded, want error")
	}
	if _, err := os.Lstat(filepath.Join(outside2, "out.txt")); err == nil {
		t.Fatal("escape: bytes landed outside after post-swap create")
	}

	// Production ReadFile is not redirected either: an absolute
	// symlink planted at a component is reinterpreted rootfs-relative
	// (usrmerge semantics), never followed to the host target.
	base3 := t.TempDir()
	rootfs3 := filepath.Join(base3, "rootfs")
	outside3 := filepath.Join(base3, "outside")
	if err := os.MkdirAll(rootfs3, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside3, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside3, "secret.txt"), []byte("host-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside3, filepath.Join(rootfs3, "work")); err != nil {
		t.Fatal(err)
	}
	s3 := &podmanSandbox{rootfs: rootfs3, id: "toctou-read"}
	got, err := s3.ReadFile(context.Background(), "/work/secret.txt")
	if err == nil {
		t.Fatalf("ReadFile through a planted absolute symlink = %q, want error (host bytes must never flow back)", got)
	}
}

// writeFileSwapRound runs one 500-iteration swap race on a fresh tree
// and reports whether any bytes landed outside the rootfs.
func writeFileSwapRound(t *testing.T) bool {
	t.Helper()
	base := t.TempDir()
	rootfs := filepath.Join(base, "rootfs")
	outside := filepath.Join(base, "outside")
	work := filepath.Join(rootfs, "work")
	stash := filepath.Join(rootfs, "work-stash")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &podmanSandbox{rootfs: rootfs, id: "toctou-race"}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if err := os.Rename(work, stash); err != nil {
				continue
			}
			if err := os.Symlink(outside, work); err != nil {
				_ = os.Rename(stash, work)
				continue
			}
			_ = os.Remove(work)
			_ = os.Rename(stash, work)
		}
	}()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 500; i++ {
			_ = s.WriteFile(context.Background(), "/work/out.txt", []byte("payload"))
		}
	}()
	<-done
	close(stop)
	wg.Wait()
	_, err := os.Lstat(filepath.Join(outside, "out.txt"))
	return err == nil
}
