// Shim for internal/cpu: go2v builds with the purego tag, so every
// hardware-acceleration flag is false and the pure-Go paths run.
module go_internal_cpu

pub struct X86Features {
pub:
	has_adx       bool
	has_aes       bool
	has_avx       bool
	has_avx2      bool
	has_avx512f   bool
	has_bmi1      bool
	has_bmi2      bool
	has_erms      bool
	has_fma       bool
	has_os_xsave  bool
	has_pclmulqdq bool
	has_popcnt    bool
	has_rdtscp    bool
	has_sha       bool
	has_sse3      bool
	has_sse41     bool
	has_sse42     bool
	has_ssse3     bool
}

pub struct ARM64Features {
pub:
	has_aes     bool
	has_pmull   bool
	has_sha1    bool
	has_sha2    bool
	has_sha3    bool
	has_sha512  bool
	has_crc32   bool
	has_atomics bool
	has_cpuid   bool
	has_dit     bool
	is_neoverse bool
}

pub struct S390XFeatures {
pub:
	has_zarch  bool
	has_stfle  bool
	has_ldisp  bool
	has_eimm   bool
	has_dfp    bool
	has_etf3eh bool
	has_msa    bool
	has_aes    bool
	has_aescbc bool
	has_aesctr bool
	has_aesgcm bool
	has_ghash  bool
	has_sha1   bool
	has_sha256 bool
	has_sha512 bool
	has_sha3   bool
	has_vx     bool
	has_vxe    bool
	has_kdsa   bool
	has_ecdsa  bool
	has_eddsa  bool
}

pub struct Loong64Features {
pub:
	has_lsx  bool
	has_lasx bool
	has_crc32 bool
	has_lamcas bool
	has_lam_bh bool
}

pub struct PPC64Features {
pub:
	has_darn  bool
	has_scv   bool
	is_power8 bool
	is_power9 bool
	is_power10 bool
}

pub const x86 = X86Features{}
pub const arm64 = ARM64Features{}
pub const s390_x = S390XFeatures{}
pub const s390x = S390XFeatures{}
pub const loong64 = Loong64Features{}
pub const ppc64 = PPC64Features{}

pub const cache_line_size = usize(64)
pub const debug_options = false
