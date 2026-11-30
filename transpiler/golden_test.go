package transpiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestMain keeps this package's scratch (per-run V caches, tcc objects) off
// the shared /tmp tmpfs: bare `go test ./...` inherits the environment's
// TMPDIR, and the default 2GB tmpfs has cramped under many parallel
// runs (V-compiler SIGSEGVs were one symptom). scripts/golden.sh and
// gate.sh already export their own TMPDIR; this covers direct go test.
func TestMain(m *testing.M) {
	d := filepath.Join("..", "scripts", ".tmp", "tmp")
	if err := os.MkdirAll(d, 0o755); err != nil {
		d = os.TempDir()
	}
	if ad, err := filepath.Abs(d); err == nil {
		// absolute: t.TempDir() puts the V working dirs INSIDE TMPDIR, and
		// the child V process would resolve a relative TMPDIR against its
		// own cwd, breaking cache/tcc paths.
		d = ad
	}
	os.Setenv("TMPDIR", d)
	os.Exit(m.Run())
}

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
			// Serial on purpose: go test -race proved TranspileDir calls
			// still contend (goldenSem gates the V builds); the shared state
			// itself is per-Program now, so relaxing this is a harness
			// decision, not a correctness one.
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
			cmd.Env = append(os.Environ(), "VCACHE="+vcache, "V_C_ERROR_BUG_REPORT_DISABLED=1")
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
