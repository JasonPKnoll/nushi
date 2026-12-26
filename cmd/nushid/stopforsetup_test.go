package main

import (
	"os"
	"time"
)

// setupTarget is the variable a test of -stop-for-setup starts a copy of
// this test binary with, to stand in for one of an install's programs:
// "daemon" waits for its stop event as a daemon does, "deaf" makes none.
const setupTarget = "NUSHID_TEST_SETUP_TARGET"

// runSetupTarget is that copy's life: until its stop event is set, or a
// minute for one that makes none (its test ends it before then).
func runSetupTarget(how string) {
	if how != "daemon" {
		time.Sleep(time.Minute)
		return
	}
	stop := make(chan os.Signal, 1)
	watchStopEvent(stop)
	<-stop
}
