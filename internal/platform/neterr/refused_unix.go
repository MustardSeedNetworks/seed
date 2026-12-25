// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package neterr

import "syscall"

const errRefused = syscall.ECONNREFUSED
