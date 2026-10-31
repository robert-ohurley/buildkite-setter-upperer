//go:build !windows

package main

import "errors"

func serviceRun() error { return errors.New("service-run is only used by the Windows service") }
