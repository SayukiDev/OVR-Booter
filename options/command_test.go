package options

import "testing"

func TestCommandWords(t *testing.T) {
	for _, c := range []struct {
		path, line string
		windows    bool
	}{
		{"/usr/bin/foo", "/usr/bin/foo", false},
		{"/opt/My App/run.sh", "'/opt/My App/run.sh'", false},
		{"/opt/it's/run", `'/opt/it'\''s/run'`, false},
		{"/opt/日本語/run", "/opt/日本語/run", false},
		{`C:\Tools\a.exe`, `C:\Tools\a.exe`, true},
		{`C:\Program Files\a.exe`, `"C:\Program Files\a.exe"`, true},
	} {
		line := quoteCommand(c.path, c.windows)
		if line != c.line {
			t.Errorf("quote %q = %q, want %q", c.path, line, c.line)
		}
		// What was quoted reads back, with arguments after it too.
		if got := firstWord(line+" --flag x", c.windows); got != c.path {
			t.Errorf("first word of %q = %q, want %q", line, got, c.path)
		}
	}
	if got := firstWord(`"/a b/c" d`, false); got != "/a b/c" {
		t.Errorf("got %q", got)
	}
	if got := firstWord(`/a\ b/c d`, false); got != "/a b/c" {
		t.Errorf("got %q", got)
	}
	if got := CommandPath("steam -silent"); got != "" {
		t.Errorf("a name gave %q", got)
	}
}
