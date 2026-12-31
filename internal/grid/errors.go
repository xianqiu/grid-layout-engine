package grid

import "errors"

// ErrInputLimit indicates that the input exceeds the supported size.
var ErrInputLimit = errors.New("layout input exceeds size limit")

// ErrResourceLimit indicates that search or output limits prevented a solution.
var ErrResourceLimit = errors.New("layout resource limit reached")

var ErrInvalidInput = errors.New("invalid layout input")

var ErrNoLayoutFound = errors.New("layout search did not find a solution")
