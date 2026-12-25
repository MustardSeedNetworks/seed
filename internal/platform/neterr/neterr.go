// SPDX-License-Identifier: BUSL-1.1

// Package neterr tells connection errors apart by their code: their text is in
// the language of the operating system.
package neterr

import "errors"

// Refused reports whether the peer answered that nothing listens on the port.
func Refused(err error) bool { return errors.Is(err, errRefused) }
