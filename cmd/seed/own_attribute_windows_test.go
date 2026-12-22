// SPDX-License-Identifier: BUSL-1.1

package main

import "testing"

// ownAttribute does nothing: on Windows entries always move one by one.
func ownAttribute(*testing.T, string) {}
