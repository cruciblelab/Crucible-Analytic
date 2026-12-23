package relupdate

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// namesThatLeave runs do and reports every name that was moved out of dir
// or deleted from it meanwhile. The kernel is asked, because the moment a
// file is absent for is far too short to see by looking.
func namesThatLeave(t *testing.T, dir string, do func()) []string {
	t.Helper()
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if _, err := syscall.InotifyAddWatch(fd, dir, syscall.IN_MOVED_FROM|syscall.IN_DELETE); err != nil {
		t.Fatal(err)
	}
	do()
	var left []string
	buf := make([]byte, 64<<10)
	for {
		n, err := syscall.Read(fd, buf)
		if err != nil || n <= 0 {
			return left
		}
		for at := 0; at+syscall.SizeofInotifyEvent <= n; {
			size := int(binary.NativeEndian.Uint32(buf[at+12:]))
			name := buf[at+syscall.SizeofInotifyEvent : at+syscall.SizeofInotifyEvent+size]
			left = append(left, string(bytes.TrimRight(name, "\x00")))
			at += syscall.SizeofInotifyEvent + size
		}
	}
}

// TestNoServiceIsWithoutItsBinaryAtAnyMomentOfTheSwap.
//
// The current binaries used to be moved aside first and the new ones
// written afterwards. A machine that lost power in between came back with
// no collector to start, and with no upgrader to put one back.
func TestNoServiceIsWithoutItsBinaryAtAnyMomentOfTheSwap(t *testing.T) {
	names := []string{"collector", "panel", "upgrader"}
	for _, c := range []struct {
		name     string
		rollback bool
		want     string
	}{
		{"an install that works", false, "yeni"},
		{"an install that is rolled back", true, "eski"},
	} {
		t.Run(c.name, func(t *testing.T) {
			prefix := anInstallation(t, "eski", names...)
			binDir := filepath.Join(prefix, "bin")
			in := Installer{Prefix: prefix, Verify: func(_ context.Context, path string) error {
				if c.rollback && strings.HasPrefix(path, binDir) {
					return errors.New("it does not run from here")
				}
				return nil
			}}
			left := namesThatLeave(t, binDir, func() {
				res, err := in.Install(context.Background(), aPackage(t, "yeni", 0, names...))
				if res.RolledBack != c.rollback || (err != nil) != c.rollback {
					t.Fatalf("rolled back %v: %v", res.RolledBack, err)
				}
			})
			for _, b := range names {
				for _, gone := range left {
					if gone == b {
						t.Errorf("%s was taken out of the directory its unit starts it from", b)
					}
				}
				if got := run(t, filepath.Join(binDir, b)); !strings.Contains(got, c.want) {
					t.Errorf("%s is %q, want the %s one", b, got, c.want)
				}
			}
			if stray, _ := filepath.Glob(filepath.Join(binDir, "*.new")); len(stray) > 0 {
				t.Errorf("left behind: %v", stray)
			}
		})
	}
}

// TestAPackageThatCannotBeWrittenReplacesNothing: a disk that fills up
// while the package is written, or while the current binaries are being
// copied. Found before the first one is replaced, so there is nothing to
// undo and the running files are the same files.
func TestAPackageThatCannotBeWrittenReplacesNothing(t *testing.T) {
	names := []string{"collector", "panel"}
	// A directory where the second file has to be written, or read.
	for name, inTheWay := range map[string]string{
		"the new one cannot be written":  "panel.new/x",
		"the current one cannot be kept": "panel/x",
	} {
		t.Run(name, func(t *testing.T) {
			prefix := anInstallation(t, "eski", "collector")
			binDir := filepath.Join(prefix, "bin")
			if err := os.MkdirAll(filepath.Join(binDir, inTheWay), 0o755); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(filepath.Join(binDir, "collector"))
			if err != nil {
				t.Fatal(err)
			}

			res, err := Installer{Prefix: prefix}.Install(context.Background(), aPackage(t, "yeni", 0, names...))
			if err == nil || !strings.Contains(err.Error(), "nothing was replaced") {
				t.Fatalf("the message does not say that nothing was replaced: %v", err)
			}
			if res.RolledBack || res.Previous != "" || len(res.Installed) > 0 {
				t.Errorf("nothing was replaced and the result is %+v", res)
			}
			if after, err := os.Stat(filepath.Join(binDir, "collector")); err != nil || !os.SameFile(after, before) {
				t.Errorf("the collector is no longer the file it was (%v)", err)
			}
			for _, left := range []string{"collector.new", ".previous-*"} {
				if found, _ := filepath.Glob(filepath.Join(binDir, left)); len(found) > 0 {
					t.Errorf("left behind: %v", found)
				}
			}
		})
	}
}

// TestTheNewBinariesAreOnTheDiskBeforeAnyIsReplaced: a rename can reach
// the disk before the contents of the file it names, and a machine that
// loses power then comes back with an empty collector.
func TestTheNewBinariesAreOnTheDiskBeforeAnyIsReplaced(t *testing.T) {
	names := []string{"collector", "panel"}
	prefix := anInstallation(t, "eski", names...)
	binDir := filepath.Join(prefix, "bin")
	keep := filepath.Join(binDir, ".previous-20261223-000000")

	replaced := func() bool {
		return strings.Contains(run(t, filepath.Join(binDir, "collector")), "yeni")
	}
	early, late := map[string]bool{}, map[string]bool{}
	real := fsync
	t.Cleanup(func() { fsync = real })
	fsync = func(f *os.File) error {
		if replaced() {
			late[f.Name()] = true
		} else {
			early[f.Name()] = true
		}
		return real(f)
	}

	in := Installer{Prefix: prefix, Now: func() time.Time { return time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC) }}
	res, err := in.Install(context.Background(), aPackage(t, "yeni", 0, names...))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		filepath.Join(binDir, "collector.new"), filepath.Join(binDir, "panel.new"),
		filepath.Join(keep, "collector"), filepath.Join(keep, "panel"), keep, binDir,
	} {
		if !early[want] {
			t.Errorf("%s was not on the disk before the first binary was replaced", want)
		}
	}
	if !late[binDir] {
		t.Error("the replacement itself was not written to the disk")
	}

	// And the same for putting them back.
	early, late = map[string]bool{}, map[string]bool{}
	if err := in.Restore(res.Previous); err != nil {
		t.Fatal(err)
	}
	if !late[filepath.Join(binDir, "collector.new")] || !early[binDir] {
		t.Errorf("a restore was not written to the disk: %v, then %v", late, early)
	}
}
