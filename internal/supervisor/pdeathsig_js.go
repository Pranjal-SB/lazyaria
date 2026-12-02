package supervisor

import "syscall"

// js/wasm cannot start processes; this only lets the package build.
func sysProcAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{} }
