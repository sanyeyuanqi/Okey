package service

// ValidationError identifies invalid input that can be explained to the caller.
type ValidationError struct{ error }

func (e ValidationError) Unwrap() error { return e.error }
