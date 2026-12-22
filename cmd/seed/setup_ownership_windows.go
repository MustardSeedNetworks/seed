package main

import "os"

// On Windows a new directory or file inherits its parent's access control,
// which already admits the account the service runs as.

func giveOwnerOf(*os.Root, string) error { return nil }

func giveDirOwner(string) error { return nil }
