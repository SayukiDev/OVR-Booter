package apps

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

// startMenus are the Programs folders of the Start menu, the user's own
// first.
func startMenus() []string {
	var dirs []string
	for _, key := range []string{"APPDATA", "ProgramData"} {
		if base := os.Getenv(key); base != "" {
			dirs = append(dirs, filepath.Join(base, "Microsoft", "Windows", "Start Menu", "Programs"))
		}
	}
	return dirs
}

// shell reads shortcuts with the Windows Script Host's shell object. It
// belongs to the thread that made it.
type shell struct {
	obj *ole.IDispatch
}

// openShell locks the goroutine to its thread, for COM, until close.
func openShell() (*shell, error) {
	runtime.LockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		// S_FALSE says the thread already has COM: that is no failure, and
		// is undone like a first initialization.
		if oe, ok := err.(*ole.OleError); !ok || oe.Code() != 1 {
			runtime.UnlockOSThread()
			return nil, err
		}
	}
	unknown, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		ole.CoUninitialize()
		runtime.UnlockOSThread()
		return nil, err
	}
	defer unknown.Release()
	obj, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		ole.CoUninitialize()
		runtime.UnlockOSThread()
		return nil, err
	}
	return &shell{obj: obj}, nil
}

func (s *shell) close() {
	s.obj.Release()
	ole.CoUninitialize()
	runtime.UnlockOSThread()
}

// read reads the shortcut at path, or reports false for one that does not
// start a program: a folder, a document, a page of the web.
func (s *shell) read(path string) (Entry, bool) {
	v, err := oleutil.CallMethod(s.obj, "CreateShortcut", path)
	if err != nil {
		return Entry{}, false
	}
	link := v.ToIDispatch()
	defer link.Release()

	prop := func(name string) string {
		p, err := oleutil.GetProperty(link, name)
		if err != nil {
			return ""
		}
		defer p.Clear()
		return p.ToString()
	}
	target := prop("TargetPath")
	if !strings.EqualFold(filepath.Ext(target), ".exe") {
		return Entry{}, false
	}
	e := Entry{
		Source:  path,
		Name:    strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Path:    target,
		WorkDir: prop("WorkingDirectory"),
	}
	if args := prop("Arguments"); strings.TrimSpace(args) != "" {
		// The arguments are a command line: split as the program would.
		if split, err := windows.DecomposeCommandLine(args); err == nil {
			e.Args = split
		} else {
			e.Args = strings.Fields(args)
		}
	}
	return e, true
}

// uninstaller reports whether a shortcut is there to remove its app.
func uninstaller(name string) bool {
	name = strings.ToLower(name)
	return strings.Contains(name, "uninstall") || strings.Contains(name, "アンインストール")
}

// List lists the apps of the Start menu by name.
func List() ([]Entry, error) {
	sh, err := openShell()
	if err != nil {
		return nil, err
	}
	defer sh.close()

	var list []Entry
	seen := map[string]bool{}
	for _, dir := range startMenus() {
		_ = filepath.WalkDir(dir, func(path string, de fs.DirEntry, err error) error {
			if err != nil || de.IsDir() || !strings.EqualFold(filepath.Ext(path), ".lnk") {
				return nil
			}
			e, ok := sh.read(path)
			if !ok || uninstaller(e.Name) {
				return nil
			}
			// The same app is often in both menus.
			key := strings.ToLower(e.Name + "\x00" + e.Path + "\x00" + strings.Join(e.Args, "\x00"))
			if !seen[key] {
				seen[key] = true
				list = append(list, e)
			}
			return nil
		})
	}
	return sorted(list), nil
}

// Resolve reads the shortcut a source names again.
func Resolve(source string) (Entry, error) {
	if _, err := os.Stat(source); err != nil {
		return Entry{}, ErrNotFound
	}
	sh, err := openShell()
	if err != nil {
		return Entry{}, err
	}
	defer sh.close()
	if e, ok := sh.read(source); ok {
		return e, nil
	}
	return Entry{}, ErrNotFound
}
