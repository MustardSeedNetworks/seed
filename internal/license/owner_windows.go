// SPDX-License-Identifier: BUSL-1.1

package license

import "errors"

// DirOwner is not needed on Windows, where an elevated console writes the
// service's directory.
func DirOwner(string) (Owner, error) { return Owner{}, errors.ErrUnsupported }
