package fetch

import "errors"

var ErrSaturated = errors.New("queue is full")

var ErrUnavailable = errors.New("no worker reachable")
