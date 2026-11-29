package transpiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// vBinary finds the V compiler: $V, then PATH.
func vBinary(t *testing.T) string {
	if v := os.Getenv("V"); v != "" {
		return v
	}
	if p, err := exec.LookPath("v"); err == nil {
		return p
	}
	t.Skip("V compiler not found (set $V or add v to PATH)")
	return ""
}

// goldenSem caps concurrent V builds: several programs translate to full
// module trees (go_types-scale), which exceeds available memory when every
// test builds at once.
var goldenSem = make(chan struct{}, 1)

// TestGolden transpiles each program in testdata/golden and checks that the
// V build prints exactly what the Go program prints.
func TestGolden(t *testing.T) {
	v := vBinary(t)
	dirs, _ := filepath.Glob("../testdata/golden/*")
	for _, dir := range dirs {
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			continue
		}
		dir := dir
		t.Run(filepath.Base(dir), func(t *testing.T) {
			// Serial on purpose: TranspileDir mutates package-level state
			// (refMaps, ifaceMethods, initCounter), so concurrent calls race.
			want, err := exec.Command("go", "run", "./"+dir).CombinedOutput()
			if err != nil {
				t.Fatalf("go run: %v\n%s", err, want)
			}
			res, err := TranspileDir(dir)
			if err != nil {
				t.Fatalf("transpile: %v", err)
			}
			out := t.TempDir()
			if err := res.WriteDir(out); err != nil {
				t.Fatal(err)
			}
			goldenSem <- struct{}{}
			defer func() { <-goldenSem }()
			// V resolves module imports relative to the working directory.
			cmd := exec.Command(v, "-enable-globals", "-w", "run", ".")
			cmd.Dir = out
			// Cache per worktree and per program: sibling checkouts running
			// the same tests must not share (and corrupt) one cache.
			wd, _ := os.Getwd()
			tree := filepath.Base(filepath.Dir(wd))
			cmd.Env = append(os.Environ(), "VCACHE="+filepath.Join(os.TempDir(), "go2v-vcache", tree, filepath.Base(dir)))
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("v run: %v\n%s\n--- V source in %s\n%s", err, stderr.String(), out, dump(res))
			}
			if got := stdout.String(); got != string(want) {
				t.Errorf("output mismatch\n--- go\n%s\n--- v\n%s", want, got)
			}
			for _, w := range res.Warnings {
				t.Logf("warning: %s", w)
			}
		})
	}
}

func dump(r *Result) string {
	var b bytes.Buffer
	for name, src := range r.Files {
		b.WriteString("// ==== " + name + " ====\n" + src)
	}
	return b.String()
}
