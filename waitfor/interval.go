package main

import (
	"errors"
	"math"
	"strconv"
	"time"
)

// interval accepts the original unsigned seconds syntax and Go durations.
// Both flags and their environment variables go through Set.
type interval struct {
	time.Duration
}

func (i *interval) Set(value string) error {
	if seconds, err := strconv.ParseUint(value, 0, 64); err == nil {
		if seconds > math.MaxInt64/uint64(time.Second) {
			return errors.New("seconds overflow time.Duration")
		}

		i.Duration = time.Duration(seconds) * time.Second
		return nil
	}

	d, err := time.ParseDuration(value)
	if err != nil {
		return err
	}

	i.Duration = d
	return nil
}
