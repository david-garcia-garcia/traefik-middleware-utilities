//go:build !race

package lru

// raceDetectorOn is false in normal builds.
const raceDetectorOn = false
