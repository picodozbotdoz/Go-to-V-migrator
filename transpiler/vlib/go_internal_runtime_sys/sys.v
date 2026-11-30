// Shim for the internal/runtime/sys bits crypto uses (no DIT on the V port).
module go_internal_runtime_sys

pub const dit_supported = false

pub fn enable_dit() bool {
	return false
}

pub fn disable_dit() {}
