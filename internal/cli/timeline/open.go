package timeline

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/macintacos/coroner/internal/cli/clikit"
)

// Opener is the program that opens a file in the default app on goos: open on darwin, xdg-open
// on linux when DISPLAY or WAYLAND_DISPLAY is set, and none elsewhere, on a Linux console with
// no display, or over SSH, where the app would open on the far machine's screen.
func Opener(goos string, lookupEnv func(string) (string, bool)) (string, bool) {
	for _, key := range []string{"SSH_CONNECTION", "SSH_TTY"} {
		if _, ok := lookupEnv(key); ok {
			return "", false
		}
	}

	switch goos {
	case "darwin":
		return "open", true
	case "linux":
		_, x11 := lookupEnv("DISPLAY")
		_, wayland := lookupEnv("WAYLAND_DISPLAY")
		if x11 || wayland {
			return "xdg-open", true
		}
	}

	return "", false
}

// AttachmentOpener returns the viewer's Open, which writes each file into its own directory
// under one private temporary directory and opens it with program, and a remove that deletes
// that directory and refuses any later Open. Its errors never quote a path.
func AttachmentOpener(ctx context.Context, app clikit.App, program string) (func(string, []byte) error, func() error) {
	files := &openedFiles{app: app}

	open := func(name string, content []byte) error {
		path, err := files.write(name, content)
		if err != nil {
			return err
		}

		return pathFree("run "+program, app.OpenWith(ctx, program, path))
	}

	return open, files.remove
}

// openedFiles is the private directory AttachmentOpener writes into, made on its first write;
// its methods are safe for concurrent use, as the viewer's commands run concurrently.
type openedFiles struct {
	app    clikit.App
	mu     sync.Mutex
	dir    string
	count  int
	closed bool
}

// write writes content to a new file called name and returns its absolute path, and refuses a
// name that is not a single local file name.
func (f *openedFiles) write(name string, content []byte) (string, error) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name {
		return "", errors.New("the attachment's name is not a single file name")
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.closed {
		return "", errors.New("the viewer has closed")
	}

	if f.dir == "" {
		dir, err := f.app.MkdirTemp("", "coroner-*")
		if err != nil {
			return "", pathFree("make a private directory", err)
		}
		f.dir = dir
	}

	f.count++
	sub := filepath.Join(f.dir, strconv.Itoa(f.count))
	err := f.app.MkdirAll(sub, 0o700)
	if err != nil {
		return "", pathFree("make a private directory", err)
	}

	path := filepath.Join(sub, name)
	err = f.app.WriteFile(path, content, 0o600)
	if err != nil {
		return "", pathFree("write the file", err)
	}

	return filepath.Abs(path)
}

// remove deletes the private directory and refuses any later write.
// ponytail: files go at quit, so an app that reads lazily finds them gone; sweep coroner-* left
// by earlier runs at start if that bites
func (f *openedFiles) remove() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.closed = true
	if f.dir == "" {
		return nil
	}

	return pathFree("remove the opened attachments", f.app.RemoveAll(f.dir))
}

// pathFree is err after the words saying what failed, its *fs.PathError replaced by that error's
// Err, since the path holds the attachment's filename.
func pathFree(what string, err error) error {
	if err == nil {
		return nil
	}
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		err = pathErr.Err
	}

	return fmt.Errorf("couldn't %s: %w", what, err)
}
