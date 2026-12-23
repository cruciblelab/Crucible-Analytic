package relupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Installing a verified package, and putting it back when it does not
// work.
//
// # Why this file is written defensively even though the package is ours
//
// By the time anything here runs, the package has been fetched over
// https, unpacked with every hostile shape refused, checked against our
// signature and checked file by file against its own list. What is left
// is genuinely ours.
//
// It can still be wrong. A release built for the wrong architecture, a
// binary that panics on a libc this machine does not have, a version
// with a startup bug we did not catch: all of those are packages we
// really signed. The signature says who made it, never that it works
// here.
//
// And the cost of finding out late is the customer's website. The
// collector stands in front of it; a collector that does not start takes
// the site down, and the panel that would let somebody press "undo" may
// be down beside it.
//
// # So the order is: check, then replace, then check again
//
//  1. Every new binary is run with -version, in the unpacked directory,
//     before anything is touched. Wrong architecture, truncated file,
//     missing library and startup panic all fail here - and failing here
//     costs nothing, because nothing has been replaced yet.
//  2. The new ones are written beside the current ones, and the current
//     ones are copied into a checkpoint. A full disk fails here, and that
//     still costs nothing.
//  3. The new ones are renamed over the current ones, one by one. Every
//     name a unit starts is there at every moment, so a machine that loses
//     power halfway comes back with a mixture of whole binaries rather
//     than without a collector - or without the upgrader that would have
//     repaired it.
//  4. Each installed binary is run with -version again.
//  5. Any failure in 3 or 4 puts the old ones back.
//
// Step 1 is what makes step 5 rare. A rollback is the path with the
// least testing in any system, because it runs only when something else
// has already gone wrong - so the design's job is to make the common
// failures happen before there is anything to roll back.
//
// # What -version proves, and what it does not
//
// It proves the file exists, is executable on this machine, links, and
// reaches its own main. That is exactly the set of failures a mismatched
// package produces, and it is not a substitute for the service actually
// serving. Whether a restarted collector is healthy is a bigger question
// than this file answers - see Installer.Restart.

// ErrNoBinaries means the package's signed list names nothing under
// bin/, which a real one always does.
var ErrNoBinaries = errors.New("relupdate: the package carries no binaries")

// Result is what happened, in the shape the queue records.
type Result struct {
	// Installed names the binaries that were replaced.
	Installed []string
	// RolledBack is true when the previous binaries were put back.
	RolledBack bool
	// Restarted names the services that were restarted, empty when
	// nothing was.
	Restarted []string
	// Previous is where the binaries that were replaced were put, empty
	// when nothing was replaced.
	//
	// Returned rather than kept private because the checkpoint outlives
	// this function: whether the new binaries *work* is only knowable
	// after the services have been restarted and have written a
	// heartbeat, which happens minutes later and in the caller. A
	// rollback that could only be triggered from inside Install would be
	// a rollback that cannot be triggered by the evidence that matters.
	Previous string
}

// Installer replaces the binaries under Prefix.
type Installer struct {
	// Prefix is the installation root; binaries live in Prefix/bin.
	Prefix string

	// Verify runs a binary and reports whether it works. Nil means
	// versionCheck, which runs it with -version.
	//
	// Injectable so the tests can make a binary fail on demand without
	// shipping a broken one, and so a caller with a better check than
	// "it prints its version" can supply one.
	Verify func(ctx context.Context, path string) error

	// Restart restarts the services after a successful install. Nil
	// means nothing is restarted, and that is the honest default.
	//
	// # Why this is a hook rather than a systemctl call
	//
	// Restarting a unit needs authority this process does not have: the
	// upgrader runs as crucible-upgrader, and the four services run as
	// crucible under units root owns. Granting it is a deployment
	// decision with a real blast radius - a process that can restart
	// services is a process that can stop them - so it is granted
	// explicitly, in a file an operator writes, or not at all.
	//
	// When it is nil the install still happens and the panel says a
	// restart is needed. That is a worse experience than a button that
	// finishes the job, and it is a better one than a component that
	// quietly acquired the power to stop the customer's website.
	Restart func(ctx context.Context) ([]string, error)

	// Now is time.Now, so a test can name the keep directory.
	Now func() time.Time
}

// ErrNotEnabledHere means this process cannot replace the binaries on
// this machine.
//
// On a systemd install that is the ordinary state until the operator
// opens the binary directory to the upgrader (KURULUM.md 13.5): the
// directory is root's, and the upgrader's unit mounts /opt read-only.
// Both are deliberate. A process that fetches archives from the network
// should not hold the power to replace the program in front of the
// customer's website unless somebody decided that it should.
var ErrNotEnabledHere = errors.New("updates from the panel are not enabled on this machine")

// ErrNoBinaryDirectory means Prefix/bin is not there, so no service runs
// from it and whatever was installed into it would run nowhere.
var ErrNoBinaryDirectory = errors.New("relupdate: there is no binary directory under the configured prefix")

// Writable reports whether this process can replace the binaries under
// Prefix, asked the only way that answers it: by creating a file there
// and removing it again.
//
// # Why a probe and not a look at the mode
//
// Two things stand between the upgrader and Prefix/bin under systemd,
// and metadata sees only one of them. The directory's owner and mode say
// root:root 0755 unless the operator opened it; the unit's
// ProtectSystem=strict mounts /opt read-only whatever the mode says.
// Measured with the real binary under a reproduction of that sandbox:
// with the mode opened and the unit unchanged, the install still failed
// with "read-only file system" (NOTES, "V systemd altında", S3).
// backup.Runner.Writable asks the same way, for the same reason.
//
// # And a missing directory is its own answer
//
// Install creates Prefix/bin when it is absent, and that is how a wrong
// prefix used to succeed: the binaries went into a directory nothing
// runs from and the page said the update was installed. Every service
// runs from that directory, so on a real machine it exists; when it does
// not, the prefix is what is wrong, and the message says so rather than
// sending somebody to open a directory that is not there.
func (in Installer) Writable() error {
	dir := filepath.Join(in.Prefix, "bin")
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: %s does not exist, so no service runs from it. The prefix in "+
			"upgrader.toml's [release] section has to name where the running binaries are",
			ErrNoBinaryDirectory, dir)
	case err != nil:
		return fmt.Errorf("relupdate: %s: %w", dir, err)
	case !info.IsDir():
		return fmt.Errorf("%w: %s is not a directory", ErrNoBinaryDirectory, dir)
	}
	f, err := os.CreateTemp(dir, ".write-probe-")
	if err != nil {
		return fmt.Errorf("%w: %s cannot be written by the upgrader (%v). On a systemd "+
			"install this is a step the operator takes once: KURULUM.md, section 13.5, "+
			"\"İsteğe bağlı: panelden güncellemeyi açın\"", ErrNotEnabledHere, dir, err)
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("%w: %s: %v", ErrNotEnabledHere, dir, err)
	}
	return os.Remove(name)
}

// Install replaces the binaries under Prefix with the package's.
//
// pkg must be one Source.Fetch returned: this function does no
// verification of its own, because a second, weaker copy of the checks in
// fetch.go would be a second answer to "is this ours" and the weaker
// answer is the one that would eventually be consulted.
//
// What it does do is take the names from pkg and never list the
// directory. It used to, and a file in bin/ that the signed list did not
// name was therefore executed here and installed.
func (in Installer) Install(ctx context.Context, pkg Package) (Result, error) {
	var res Result

	root, newBins := pkg.Root, pkg.Binaries

	// ---- 1. every new binary runs, before anything is touched ----
	if err := in.runsHere(ctx, pkg); err != nil {
		return res, err
	}

	binDir := filepath.Join(in.Prefix, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return res, err
	}

	// ---- 2. the new ones beside the old, and a copy of the old ----
	//
	// The checkpoint is beside the destination rather than in /tmp, so
	// every rename below is within one filesystem. A rollback that could
	// fail with "invalid cross-device link" is a rollback that fails
	// exactly when it is needed.
	now := in.Now
	if now == nil {
		now = time.Now
	}
	keep := filepath.Join(binDir, ".previous-"+now().UTC().Format("20060102-150405"))
	saved, err := stage(root, binDir, keep, newBins) // name -> its copy
	if err != nil {
		unstage(binDir, newBins)
		_ = os.RemoveAll(keep)
		return res, fmt.Errorf("relupdate: the new binaries could not be written beside "+
			"the current ones, and nothing was replaced: %w", err)
	}
	res.Previous = keep

	// ---- 3. the new ones go into place ----
	var added []string
	for _, b := range newBins {
		if err := os.Rename(stagedPath(binDir, b), filepath.Join(binDir, b)); err != nil {
			rollback(saved, binDir, added)
			unstage(binDir, newBins)
			res.Installed = nil
			res.RolledBack = true
			return res, fmt.Errorf("relupdate: installing %s failed and the previous "+
				"binaries were put back: %w", b, err)
		}
		if _, wasThere := saved[b]; !wasThere {
			added = append(added, b)
		}
		res.Installed = append(res.Installed, b)
	}
	// Not a reason to undo anything: the names are in place, and what a
	// crash could still bring back is a whole binary of the old version.
	_ = syncDir(binDir)

	// ---- 4. and they still run where they now live ----
	//
	// Step 1 already ran them in the unpacked directory. This is not the
	// same question: the file has been copied, its mode has been set,
	// and it is now on the path a unit names. A check that only ran
	// before the move would not notice a copy that lost its executable
	// bit.
	for _, b := range res.Installed {
		if err := in.verify(ctx, filepath.Join(binDir, b)); err != nil {
			rollback(saved, binDir, added)
			res.Installed = nil
			res.RolledBack = true
			return res, fmt.Errorf("relupdate: %s does not run where it was installed "+
				"and the previous binaries were put back: %w", b, err)
		}
	}

	sort.Strings(res.Installed)

	// ---- 5. and only now, if anybody granted it, a restart ----
	if in.Restart != nil {
		names, err := in.Restart(ctx)
		if err != nil {
			// Deliberately not a rollback.
			//
			// The binaries are installed and each one runs. A restart
			// that failed leaves the old processes serving from the
			// inodes they opened, which is a working system - and
			// putting the files back underneath them would fix nothing
			// while making the next restart go backwards.
			//
			// So this is reported and the install stands. The queue row
			// carries the message and the panel shows it.
			return res, fmt.Errorf("relupdate: the binaries are installed and each "+
				"one runs, but restarting the services failed. The old processes are "+
				"still serving; restart them by hand: %w", err)
		}
		res.Restarted = names
	}
	return res, nil
}

// runsHere reports whether every binary of the package runs on this
// machine, asked in the unpacked directory, where the answer costs
// nothing.
//
// All of them, not the first failure's worth: an operator who is told
// "collector is for the wrong architecture" and then, after fixing
// nothing, "beacon is too" has been made to do the same investigation
// twice.
func (in Installer) runsHere(ctx context.Context, pkg Package) error {
	if len(pkg.Binaries) == 0 {
		return ErrNoBinaries
	}
	var refused []string
	for _, b := range pkg.Binaries {
		if err := in.verify(ctx, filepath.Join(pkg.Root, "bin", b)); err != nil {
			refused = append(refused, fmt.Sprintf("%s (%v)", b, err))
		}
	}
	if len(refused) > 0 {
		return fmt.Errorf("relupdate: refusing to install a package whose "+
			"binaries do not run on this machine, and nothing was replaced: %s",
			strings.Join(refused, "; "))
	}
	return nil
}

func (in Installer) verify(ctx context.Context, path string) error {
	if in.Verify != nil {
		return in.Verify(ctx, path)
	}
	return versionCheck(ctx, path)
}

// rollback puts the saved binaries back and removes the added ones.
//
// # Why this is the plainest function in the file
//
// It runs when something else has already failed, which means it runs on
// the path with the least testing in any system and the highest cost of
// a second failure. So it does one thing per file, ignores nothing
// silently but stops for nothing either, and calls nothing that can
// itself need a rollback: no downloads, no verification, no allocation
// beyond a rename.
//
// Errors are deliberately not returned. Every caller is already
// returning a failure, and a rollback error would replace the message
// that says what actually went wrong with one about the cleanup.
func rollback(saved map[string]string, binDir string, added []string) {
	// The ones we replaced go back, over the new ones rather than after
	// removing them: a crash in here must not cost a binary either.
	for name, from := range saved {
		_ = os.Rename(from, filepath.Join(binDir, name))
	}
	// The ones this release introduced were not there before, so
	// "putting it back" means taking it away.
	for _, name := range added {
		_ = os.Remove(filepath.Join(binDir, name))
	}
	_ = syncDir(binDir)
}

// stage writes the package's binaries beside the ones in binDir and
// copies the current ones into keep, and returns once all of it is on the
// disk. Nothing a unit starts has changed when it does.
//
// The current ones are copied rather than hard-linked: the first time,
// they are root's files, and the kernel does not let another account link
// to those (fs.protected_hardlinks).
func stage(root, binDir, keep string, names []string) (map[string]string, error) {
	for _, b := range names {
		if err := writeExecutable(filepath.Join(root, "bin", b), stagedPath(binDir, b)); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(keep, 0o700); err != nil {
		return nil, err
	}
	saved := map[string]string{}
	for _, b := range names {
		cur := filepath.Join(binDir, b)
		if _, err := os.Stat(cur); errors.Is(err, fs.ErrNotExist) {
			// A binary this release adds. Nothing to save, and nothing to
			// put back if this goes wrong: the rollback removes it.
			continue
		}
		if err := writeExecutable(cur, filepath.Join(keep, b)); err != nil {
			return nil, fmt.Errorf("keeping a copy of the current %s: %w", b, err)
		}
		saved[b] = filepath.Join(keep, b)
	}
	if err := syncDir(keep); err != nil {
		return nil, err
	}
	return saved, syncDir(binDir)
}

// stagedPath is where a new binary waits until it is renamed into place.
func stagedPath(binDir, name string) string { return filepath.Join(binDir, name+".new") }

func unstage(binDir string, names []string) {
	for _, b := range names {
		_ = os.Remove(stagedPath(binDir, b))
	}
}

// copyExecutable writes src to dst, atomically, keeping it executable.
//
// Written beside dst and renamed, for the reason install.sh gives: Linux
// refuses to write to a running executable (ETXTBSY), and rename(2) over
// an open file is fine - the running process keeps its inode and the
// next start picks up the new one. It is also atomic, so dst is never
// half a binary.
func copyExecutable(src, dst string) error {
	tmp := stagedPath(filepath.Dir(dst), filepath.Base(dst))
	if err := writeExecutable(src, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// writeExecutable copies src to dst and returns once the contents are on
// the disk. A rename can get there before the contents of the file it
// names, and a machine that loses power in between starts an empty file.
//
// Copied rather than renamed from the package because the unpack
// directory is a temporary one that may be on another filesystem, and a
// cross-device rename fails.
func writeExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	// The mode again: OpenFile's permission argument is masked by umask,
	// and an upgrader running under a umask of 077 would otherwise install
	// binaries the service account cannot execute.
	err = errors.Join(err, out.Chmod(0o755))
	err = errors.Join(err, fsync(out), out.Close())
	if err != nil {
		_ = os.Remove(dst)
	}
	return err
}

// syncDir puts the names in a directory on the disk.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return fsync(d)
}

// fsync is a variable so a test can see what is written to the disk, and
// when.
var fsync = (*os.File).Sync

// versionCheck runs a binary with -version and reports whether it worked.
//
// Every binary in this project answers -version; release_test.go asserts
// it, from the package rather than from a list. So a file that does not
// is not one of ours, whatever the signature said about the archive it
// arrived in.
//
// Five seconds: printing a version string is immediate, and the failure
// this bounds is a binary that starts and then blocks - which is a
// broken binary that would otherwise hold the upgrader until the queue
// swept it.
func versionCheck(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, path, "-version").CombinedOutput()
	if err != nil {
		// The output is in the message. "exit status 1" alone sends
		// somebody to read a log that may not exist yet; the binary's
		// own complaint usually names the missing library.
		if s := said(out); s != "" {
			return fmt.Errorf("%w: %s", err, s)
		}
		return err
	}
	return nil
}

// said is a program's output as a message can carry it.
func said(out []byte) string {
	s := strings.TrimSpace(string(out))
	if len(s) > 300 {
		s = strings.ToValidUTF8(s[:300], "") + "..."
	}
	return s
}

// Restore puts a checkpoint back.
//
// # Why this is separate from Install's own rollback
//
// Install rolls back what it can see: a binary that does not copy, a
// binary that does not run where it was put. Those are knowable in the
// same function call.
//
// Whether the new version *works* is not. A collector that starts,
// listens, and cannot reach the database looks identical to a healthy
// one for as long as nobody asks it to do anything - and the thing that
// asks is the next request from the customer's website. The evidence
// arrives after the restart, in the caller, so the undo has to be
// callable from there.
//
// # What it does not do
//
// It does not restart anything. Putting the files back and leaving the
// old processes running is a coherent state - they are still serving
// from the inodes they opened - and deciding to restart is the caller's,
// because the caller is the one that knows whether a restart is what
// went wrong.
func (in Installer) Restore(previous string) error {
	if previous == "" {
		return errors.New("relupdate: there is no checkpoint to restore")
	}
	entries, err := os.ReadDir(previous)
	if err != nil {
		return fmt.Errorf("relupdate: reading the checkpoint: %w", err)
	}
	if len(entries) == 0 {
		// An empty checkpoint means the release added binaries and
		// replaced none. Restoring it would be a no-op that reported
		// success, which is a worse answer than saying so.
		return fmt.Errorf("relupdate: the checkpoint at %s is empty; this release "+
			"replaced nothing, so there is nothing to put back", previous)
	}

	binDir := filepath.Join(in.Prefix, "bin")
	var failed []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		from := filepath.Join(previous, e.Name())
		to := filepath.Join(binDir, e.Name())
		// Copied rather than renamed, so a restore that fails halfway
		// leaves the checkpoint intact and can be run again. A rename
		// would consume it on the first attempt.
		if err := copyExecutable(from, to); err != nil {
			failed = append(failed, fmt.Sprintf("%s (%v)", e.Name(), err))
		}
	}
	_ = syncDir(binDir)
	if len(failed) > 0 {
		return fmt.Errorf("relupdate: could not put back: %s", strings.Join(failed, "; "))
	}
	return nil
}

// Forget removes a checkpoint.
//
// Called only once the new version has been seen to work. Kept until
// then, and kept on the same filesystem, because a checkpoint deleted
// on the strength of "the install succeeded" is a checkpoint deleted
// before the question it answers has been asked.
func (in Installer) Forget(previous string) error {
	if previous == "" {
		return nil
	}
	return os.RemoveAll(previous)
}
