package profile

import (
	"errors"
)

var ErrBusy = errors.New("ysync daemon already running")
