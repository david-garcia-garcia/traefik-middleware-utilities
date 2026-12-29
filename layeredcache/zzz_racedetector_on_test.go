//go:build race

package layeredcache

// raceDetectorOn is true in race builds so interpreted load tests can skip races inside Yaegi.
const raceDetectorOn = true
