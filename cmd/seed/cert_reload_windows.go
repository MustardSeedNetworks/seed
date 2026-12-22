// SPDX-License-Identifier: BUSL-1.1

package main

import "os"

// notifyCertReload does nothing on Windows, which has no SIGHUP: the listener
// picks up a renewed pair from its poll of the certificate files.
func notifyCertReload(chan<- os.Signal) {}
