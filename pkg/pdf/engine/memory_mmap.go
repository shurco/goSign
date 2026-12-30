//go:build linux || darwin

package engine

import "syscall"

func reserve(size int) (memory, error) {
	reserved, err := syscall.Mmap(-1, 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	return memory{reserved}, err
}

func (m memory) release() { _ = syscall.Munmap(m.reserved) }
