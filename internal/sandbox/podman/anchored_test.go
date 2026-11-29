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
