package main

import (
	"fmt"
	"go/build"
	"os"
	"path/filepath"
)

const srcA = "package fixture\n\nfunc A() int { return 1 }\n"
const srcB = "package fixture\n"
const srcTest = "package fixture\n\nfunc hiddenX() {}\n"
const srcHidden = "package fixture\n"
const srcDoc = "// Package fixture docs.\npackage documentation\n"
const srcWindows = "package fixture\n\nfunc W() int { return 2 }\n"
const srcLinux = "package fixture\n\nfunc L() int { return 3 }\n"
const srcTagged = "//go:build linux\n\npackage fixture\n\nfunc TL() int { return 4 }\n"
const srcNotTagged = "//go:build ignore\n\npackage fixture\n\nfunc NI() {}\n"
const srcPlus = "// +build ignore\n\npackage fixture\n\nfunc PI() {}\n"
const srcMulti = "//go:build linux && !windows\n\npackage fixture\n\nfunc M() {}\n"
const srcInner = "package inner\n\nfunc In() int { return 9 }\n"
const goMod = "module gg.example/std2\n\ngo 1.24\n"

func mustWrite(path, src string) {
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		panic(err)
	}
}

func main() {
	root := filepath.Join(os.TempDir(), "go2v_std2_gobuild")
	pkg := filepath.Join(root, "fixture")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		panic(err)
	}
	mustWrite(filepath.Join(pkg, "b.go"), srcB)
	mustWrite(filepath.Join(pkg, "a.go"), srcA)
	mustWrite(filepath.Join(pkg, "c_test.go"), srcTest)
	mustWrite(filepath.Join(pkg, "_hidden.go"), srcHidden)
	mustWrite(filepath.Join(pkg, "doc.go"), srcDoc)
	mustWrite(filepath.Join(pkg, "svc_windows.go"), srcWindows)
	mustWrite(filepath.Join(pkg, "svc_linux.go"), srcLinux)
	mustWrite(filepath.Join(pkg, "tagged.go"), srcTagged)
	mustWrite(filepath.Join(pkg, "notag.go"), srcNotTagged)
	mustWrite(filepath.Join(pkg, "plus.go"), srcPlus)
	mustWrite(filepath.Join(pkg, "multi.go"), srcMulti)

	ctxt := build.Default
	ctxt.CgoEnabled = false
	ctxt.Dir = root
	ctxt.BuildTags = append(ctxt.BuildTags, "purego", "math_big_pure_go")
	p, err := ctxt.ImportDir(pkg, 0)
	if err != nil {
		panic(err)
	}
	fmt.Println("root import path:", p.ImportPath)
	fmt.Println("root name:", p.Name)
	fmt.Println("root goroot:", p.Goroot)
	fmt.Println("root files:", p.GoFiles)

	osPkg, err := ctxt.Import("os", "", 0)
	if err != nil {
		panic(err)
	}
	fmt.Println("os name:", osPkg.Name, "goroot:", osPkg.Goroot, "files:", len(osPkg.GoFiles) > 10)

	bigPkg, err := ctxt.Import("math/big", "", 0)
	if err != nil {
		panic(err)
	}
	pure := false
	for _, f := range bigPkg.GoFiles {
		if f == "arith_decl_pure.go" {
			pure = true
		}
	}
	fmt.Println("math/big name:", bigPkg.Name, "purego file:", pure)

	inner := filepath.Join(root, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		panic(err)
	}
	mustWrite(filepath.Join(inner, "inner.go"), srcInner)
	mustWrite(filepath.Join(root, "go.mod"), goMod)
	modPkg, err := ctxt.Import("gg.example/std2/inner", pkg, 0)
	if err != nil {
		panic(err)
	}
	fmt.Println("module name:", modPkg.Name, "path:", modPkg.ImportPath, "goroot:", modPkg.Goroot, "files:", modPkg.GoFiles)

	// cleanup, leaf first; removal failures are ignored so repeated runs are
	// still deterministic
	os.Remove(filepath.Join(pkg, "a.go"))
	os.Remove(filepath.Join(pkg, "b.go"))
	os.Remove(filepath.Join(pkg, "c_test.go"))
	os.Remove(filepath.Join(pkg, "_hidden.go"))
	os.Remove(filepath.Join(pkg, "doc.go"))
	os.Remove(filepath.Join(pkg, "svc_windows.go"))
	os.Remove(filepath.Join(pkg, "svc_linux.go"))
	os.Remove(filepath.Join(pkg, "tagged.go"))
	os.Remove(filepath.Join(pkg, "notag.go"))
	os.Remove(filepath.Join(pkg, "plus.go"))
	os.Remove(filepath.Join(pkg, "multi.go"))
	os.Remove(filepath.Join(inner, "inner.go"))
	os.Remove(filepath.Join(root, "go.mod"))
	os.Remove(pkg)
	os.Remove(inner)
	os.Remove(root)
	fmt.Println("cleaned:", len(osPkg.GoFiles) > 0)
}
