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
	// VCACHE is private to this test run. A fixed path shared across `go
	// test` processes is not safe: concurrent runs from different checkouts
	// compile different generated sources under the same V module names and
	// the cache hands one build another run's stale entries. t.Cleanup (not
	// defer) so the cache outlives the subtests even if they go parallel
	// again once TranspileDir stops mutating global state.
	vcache, err := os.MkdirTemp("", "go2v-golden-vcache-")
	if err != nil {
		t.Fatalf("vcache: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(vcache) })
	dirs, _ := filepath.Glob("../testdata/golden/*")
	for _, dir := range dirs {
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			continue
		}
		dir := dir
		t.Run(filepath.Base(dir), func(t *testing.T) {
			// Serial on purpose: TranspileDir mutates package-level state
			// (refMaps/ifaceMethods are reset per call in transpiler.go and
			// pmap.go), so concurrent subtests corrupt each other's output.
			// Stopgap until those become per-Program fields.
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
			cmd.Env = append(os.Environ(), "VCACHE="+vcache)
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
