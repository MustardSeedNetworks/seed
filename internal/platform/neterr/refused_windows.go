// SPDX-License-Identifier: BUSL-1.1

package neterr

import "golang.org/x/sys/windows"

// Windows never returns [syscall.ECONNREFUSED], which Go defines there too.
const errRefused = windows.WSAECONNREFUSED
