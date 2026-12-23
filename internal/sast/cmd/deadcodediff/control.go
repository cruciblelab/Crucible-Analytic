package main

// unreachableOnPurpose is the scanner's positive control: nothing calls
// it, and the allowlist says so.
//
// The gate compares two lists, and the day the last real entry was
// deleted (2026-12-23) an empty report and an empty allowlist would have
// agreed with each other whatever the scanner had actually done. This
// function has to be in every report. If the scan ever comes back
// without it - a build tag that matched nothing, a pattern that loaded no
// package - its allowlist line reads as stale and the gate goes red.
//
//lint:ignore U1000 being unused is the whole of its job
func unreachableOnPurpose() {}
