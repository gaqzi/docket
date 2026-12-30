package main

// identifiedError is a failure with an identity and its own message.
type identifiedError struct {
	error

	identity error
}

func (e identifiedError) Is(target error) bool { return target == e.identity }
