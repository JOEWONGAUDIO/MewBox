package kernel

import (
	"runtime"
	"syscall"
)

// Linux delivers Pdeathsig when the spawning thread exits. Keep that thread
// alive through Wait so that a core never outlives its manager, including
// when fnOS kills the manager without running its normal shutdown path.
func (p *process) launch() error {
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(p.done)
		p.cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
		err := p.cmd.Start()
		started <- err
		if err == nil {
			_ = p.cmd.Wait()
		}
	}()
	return <-started
}
