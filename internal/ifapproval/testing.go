package ifapproval

// OwnNames is Own for tests that name interfaces this computer does not have.
// It approves by name on Windows too, where Own takes only a present adapter.
func OwnNames(path string) Store {
	store := Own(path)
	store.adapters = nil
	return store
}
