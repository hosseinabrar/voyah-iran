package hardening

import "syscall"

// Best-effort exposure reduction. Hostile root with ptrace capability remains outside this boundary.
func Process() {
	syscall.Umask(0077)
	syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{})
	syscall.RawSyscall(syscall.SYS_PRCTL, 4, 0, 0) // PR_SET_DUMPABLE=0
}
