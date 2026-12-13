package apps

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSplitExec(t *testing.T) {
	for _, tc := range []struct {
		exec string
		want []string
	}{
		{`firefox %u`, []string{"firefox"}},
		{`/usr/bin/app --flag=%% %F --name %c`, []string{"/usr/bin/app", "--flag=%", "--name", "App"}},
		{`"/opt/My App/run" "a \"b\" \$c" ""`, []string{"/opt/My App/run", `a "b" $c`, ""}},
		{`env VAR=1 prog --file=%k`, []string{"env", "VAR=1", "prog", "--file=/x.desktop"}},
		{`flatpak run --command=app org.example.App @@u %U @@`, []string{"flatpak", "run", "--command=app", "org.example.App", "@@u", "@@"}},
	} {
		got, err := splitExec(tc.exec, "App", "/x.desktop")
		if err != nil {
			t.Fatalf("%q: %v", tc.exec, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q = %q, want %q", tc.exec, got, tc.want)
		}
	}
	for _, bad := range []string{``, `%u`, `"unclosed`} {
		if got, err := splitExec(bad, "", ""); err == nil {
			t.Errorf("%q = %q, want an error", bad, got)
		}
	}
}

func TestListAndResolve(t *testing.T) {
	user, system := filepath.Join(t.TempDir(), "applications"), filepath.Join(t.TempDir(), "applications")
	write(t, filepath.Join(system, "editor.desktop"), `[Desktop Entry]
Type=Application
Name=Editor
Name[ja]=エディタ
Name[ja_JP]=エディター
Exec=editor --new-window %F
Path=/srv/editor

[Desktop Action new]
Name=New
Exec=editor --other
`)
	write(t, filepath.Join(system, "term.desktop"), "[Desktop Entry]\nType=Application\nName=Term\nExec=top\nTerminal=true\n")
	write(t, filepath.Join(system, "settings.desktop"), "[Desktop Entry]\nType=Application\nName=Settings\nExec=settings\nNoDisplay=true\n")
	write(t, filepath.Join(system, "link.desktop"), "[Desktop Entry]\nType=Link\nName=Link\nURL=https://example.com\n")
	write(t, filepath.Join(system, "gone.desktop"), "[Desktop Entry]\nType=Application\nName=Gone\nExec=gone\n")
	write(t, filepath.Join(system, "kde", "viewer.desktop"), "[Desktop Entry]\nType=Application\nName=Viewer\nExec=viewer\n")
	// The user's folder goes first: it changes one app and removes another.
	write(t, filepath.Join(user, "gone.desktop"), "[Desktop Entry]\nType=Application\nName=Gone\nExec=gone\nHidden=true\n")
	write(t, filepath.Join(user, "game.desktop"), "[Desktop Entry]\nType=Application\nName=Game\nExec=steam steam://rungameid/1\n")

	dirs := []string{user, system}
	list := listDesktop(dirs, []string{"ja_JP", "ja"})
	var names []string
	for _, e := range list {
		names = append(names, e.Name)
	}
	// An app that asks for a terminal is listed like the others.
	if want := []string{"Game", "Term", "Viewer", "エディター"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("names = %q, want %q", names, want)
	}
	if !list[0].Indirect() || list[2].Indirect() {
		t.Error("only the Steam game hands its start over")
	}
	if list[2].Source != "kde-viewer.desktop" {
		t.Errorf("source = %q", list[2].Source)
	}

	e, err := resolveDesktop(dirs, []string{"ja"}, "editor.desktop")
	if err != nil {
		t.Fatal(err)
	}
	want := Entry{Source: "editor.desktop", Name: "エディタ", Path: "editor", Args: []string{"--new-window"}, WorkDir: "/srv/editor"}
	if !reflect.DeepEqual(e, want) {
		t.Errorf("entry = %+v, want %+v", e, want)
	}
	if e, err := resolveDesktop(dirs, nil, "kde-viewer.desktop"); err != nil || e.Name != "Viewer" {
		t.Errorf("kde-viewer.desktop = %+v, %v", e, err)
	}
	for _, id := range []string{"gone.desktop", "settings.desktop", "nothing.desktop"} {
		if _, err := resolveDesktop(dirs, nil, id); err != ErrNotFound {
			t.Errorf("%s: err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestAppImages(t *testing.T) {
	dir := t.TempDir()
	known := filepath.Join(dir, "WayVR-v26.8.0-x86_64.AppImage")
	loose := filepath.Join(dir, "alcom-1.2.0-beta.4-x86_64.AppImage")
	wrapped := filepath.Join(dir, "Tool_x86_64.appimage")
	for _, f := range []string{known, loose, wrapped} {
		write(t, f, "")
		if err := os.Chmod(f, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Neither a program nor an AppImage.
	write(t, filepath.Join(dir, "Plain-1.0.AppImage"), "")
	write(t, filepath.Join(dir, "notes.txt"), "")

	// The ones a desktop entry starts are in the list already.
	entries := []Entry{
		{Source: "wayvr.desktop", Name: "WayVR", Path: known, Args: []string{"--wait"}},
		{Source: "tool.desktop", Name: "Tool", Path: "env", Args: []string{"A=1", wrapped}},
	}
	got := listAppImages([]string{dir, filepath.Join(dir, "none")}, entries)
	want := []Entry{{Source: loose, Name: "alcom", Path: loose}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("AppImages = %+v, want %+v", got, want)
	}

	for file, name := range map[string]string{
		"WayVR-v26.8.0-x86_64.AppImage": "WayVR",
		"Tool_x86_64.appimage":          "Tool",
		"My-App.AppImage":               "My-App",
		"cursor.AppImage":               "cursor",
	} {
		if got := appImageName(file); got != name {
			t.Errorf("name of %s = %q, want %q", file, got, name)
		}
	}
}
