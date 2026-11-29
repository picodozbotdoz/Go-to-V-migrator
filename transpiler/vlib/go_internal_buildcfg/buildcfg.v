// Shim for internal/buildcfg: the Go 1.24 default experiments.
module go_internal_buildcfg

pub struct ExperimentFlags {
pub:
	alias_type_params bool = true
	range_func        bool = true
}

pub const experiment = ExperimentFlags{}
