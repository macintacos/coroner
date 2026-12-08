// Command coroner is the coroner CLI. It builds a clikit.App from the process and exits with
// cli.Run's code.
package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	// Embeds the zone database so --tz and default_timezone resolve on hosts without one.
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/mattn/go-isatty"

	"github.com/macintacos/coroner/internal/cli"
	"github.com/macintacos/coroner/internal/cli/clikit"
	"github.com/macintacos/coroner/internal/store"
	"github.com/macintacos/coroner/skills"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// Restoring default signal handling once ctx is done lets a second Ctrl-C kill at once.
	context.AfterFunc(ctx, stop)

	version := "(devel)"
	if build, ok := debug.ReadBuildInfo(); ok {
		version = build.Main.Version
	}
	code := cli.Run(ctx, clikit.App{
		Args:              os.Args[1:],
		In:                os.Stdin,
		Out:               os.Stdout,
		Err:               os.Stderr,
		InIsTTY:           isatty.IsTerminal(os.Stdin.Fd()),
		OutIsTTY:          isatty.IsTerminal(os.Stdout.Fd()),
		ErrIsTTY:          isatty.IsTerminal(os.Stderr.Fd()),
		Version:           version,
		Skill:             skills.Coroner,
		LookupEnv:         os.LookupEnv,
		ReadFile:          os.ReadFile,
		WriteFile:         os.WriteFile,
		OpenFile:          openFile,
		Open:              openRead,
		RemoveFile:        os.Remove,
		ReadDir:           os.ReadDir,
		Stat:              os.Stat,
		MkdirAll:          os.MkdirAll,
		MkdirTemp:         os.MkdirTemp,
		RemoveAll:         os.RemoveAll,
		OpenWith:          openWith,
		Now:               time.Now,
		NewID:             uuid.NewV7,
		OpenStore:         store.Open,
		OpenStoreReadOnly: store.OpenReadOnly,
		Rename:            os.Rename,
	})
	os.Exit(code)
}

func openFile(name string, flag int, perm os.FileMode) (io.WriteCloser, error) {
	return os.OpenFile(filepath.Clean(name), flag, perm)
}

// openWith opens the file at path in the default app with program, never through a shell and
// with its standard streams on /dev/null, and waits for program to exit.
func openWith(ctx context.Context, program, path string) error {
	// Allow the programs timeline.Opener picks.
	if (program != "open" && program != "xdg-open") || !filepath.IsAbs(path) {
		return errors.New("open a file only by its absolute path, with open or xdg-open")
	}

	return exec.CommandContext(ctx, program, path).Run() //nolint:gosec // G204: program is open or xdg-open and path is absolute, both checked above, so neither runs a shell or reads as an option
}

func openRead(name string) (io.ReadCloser, error) {
	return os.Open(filepath.Clean(name))
}
