package odt

// SetSpillLen sets how many blocks a text document's body holds before
// they are spilled, and returns a function that sets it back.
func SetSpillLen(n int) (restore func()) {
	old := spillLen
	spillLen = n
	return func() { spillLen = old }
}
