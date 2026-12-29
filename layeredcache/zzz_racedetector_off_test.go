//go:build !race

package layeredcache

// raceDetectorOn is false in normal builds.
const raceDetectorOn = false
