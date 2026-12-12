//go:build android && (386 || arm)

package mobile

/*
#include <errno.h>
#include <signal.h>
#include <string.h>
#include <ucontext.h>

#ifndef SYS_SECCOMP
#define SYS_SECCOMP 1
#endif

static struct sigaction before;

static void blocked(int sig, siginfo_t *info, void *context) {
	if (info->si_code == SYS_SECCOMP) {
		ucontext_t *c = context;
#if defined(__arm__)
		c->uc_mcontext.arm_r0 = -ENOSYS;
#else
		c->uc_mcontext.gregs[REG_EAX] = -ENOSYS;
#endif
		return;
	}
	// not a blocked call: the handler from before gets it when it repeats
	sigaction(sig, &before, NULL);
	raise(sig);
}

static int answer_blocked(void) {
	struct sigaction a;
	memset(&a, 0, sizeof a);
	sigemptyset(&a.sa_mask);
	a.sa_flags = SA_SIGINFO | SA_ONSTACK; // Go's threads have small stacks
	a.sa_sigaction = blocked;
	return sigaction(SIGSYS, &a, &before);
}
*/
import "C"

// Android 8 and 9 end an app that makes a system call newer than they are
// (statx, clock_gettime64) instead of answering that there is no such call.
// SQLite's C library tries those first on 32-bit and has the old call ready
// for the answer ENOSYS, so a blocked call gets that answer. The call stays
// blocked. 64-bit does not use them.
func init() { C.answer_blocked() }
