// errors.As target coverage. Two target shapes are known-fundamental
// limitations on V 0.5.2 (probed against 0.5.2 7647ce1; newer point
// releases unavailable in this environment) and are warn-and-skipped by
// the transpiler rather than covered here:
//
//   - named interface targets (`var mi MyErrIface; errors.As(err, &mi)`):
//     the shim's generic walk cannot express "implements MyErrIface" -
//     V rejects `as_[IError]` instantiations outright ("Option and Result
//     types have been split" at the smart-cast return; `return cc as T`
//     breaks V's C codegen with an unresolved generic helper), and a
//     per-node implements-check needs fmt-lane-style iface helpers
//     threaded through the walk.
//   - boxed non-struct targets (`*Stat`-style named-int errors): their V
//     nodes are ErrBox wrappers, so the dynamic type can never equal the
//     Go target type.
package main

import (
	"errors"
	"fmt"
)

var ErrBase = errors.New("base")

type WrapErr struct {
	Msg string
	Err error
}

func (w *WrapErr) Error() string { return w.Msg }

func (w *WrapErr) Unwrap() []error {
	if w.Err == nil {
		return nil
	}
	return []error{w.Err}
}

type box struct {
	W *WrapErr
	E error
}

func level(i int) error {
	switch i {
	case 0:
		return ErrBase
	case 1:
		return &WrapErr{Msg: "one", Err: ErrBase}
	case 2:
		return &WrapErr{Msg: "two", Err: ErrBase}
	}
	return nil
}

func main() {
	// struct field target
	var h box
	fmt.Println("field:", errors.As(level(1), &h.W), h.W != nil, h.W.Msg)
	// pointer-to-struct field target
	ps := &box{}
	fmt.Println("ptr field:", errors.As(level(2), &ps.W), ps.W.Msg)
	// slice element target
	sl := make([]*WrapErr, 2)
	fmt.Println("slice:", errors.As(level(1), &sl[1]), sl[1] != nil, sl[1].Msg)
	fmt.Println("slice miss:", errors.As(ErrBase, &sl[0]), sl[0] == nil, sl[1].Msg)
	// array element target
	var arr [2]*WrapErr
	fmt.Println("array:", errors.As(level(2), &arr[0]), arr[0].Msg)
	// error-interface field target: As sets it to the error itself
	var hb box
	lv := level(1)
	fmt.Println("iface field:", errors.As(lv, &hb.E), hb.E != nil, hb.E == lv)
	// miss keeps field target untouched
	fmt.Println("field miss:", errors.As(ErrBase, &h.W), h.W.Msg)
	// map-independent repeated index target with side-effect-free index expr
	idx := 0
	fmt.Println("idx var:", errors.As(level(1), &sl[idx]), sl[0].Msg)
	// var target still works
	var w *WrapErr
	fmt.Println("var:", errors.As(level(2), &w), w.Msg)
	// multi-part join with the SAME target type: Go's As picks the first
	// part in order (pins the shim's left-to-right walk)
	joined := errors.Join(level(1), level(2), ErrBase)
	var jw *WrapErr
	fmt.Println("join order:", errors.As(joined, &jw), jw.Msg)
	jw.Msg = "retargeted"
	fmt.Println("join order 2:", errors.As(joined, &jw), jw.Msg)
}
