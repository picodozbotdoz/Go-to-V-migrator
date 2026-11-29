# Pending golden programs (do not glob)

`go run` in a git WORKTREE resolves module-internal import paths that
contain a `testdata` path element against the MAIN CHECKOUT (VCS
toplevel), not the worktree: a new cross-package golden under
testdata/golden/ fails with "no required module provides package" until
its files exist in the main checkout too.

pkgs_wrap/ is complete and its Go and V outputs are verified identical
(W3 task 5 probe) - move it to testdata/golden/pkgs_wrap/ once the
commit that adds it is merged and the main checkout reflects that tip.
