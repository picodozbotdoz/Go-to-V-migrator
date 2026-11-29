// Runtime support shared by all go2v-generated modules.
module go2v

// Any is Go's empty interface (`any` / `interface{}`).
pub interface Any {}

// Nil is the value of a nil `any`. Each translated interface type gets its
// own nil struct; this one serves the empty interface.
pub struct Nil {}
