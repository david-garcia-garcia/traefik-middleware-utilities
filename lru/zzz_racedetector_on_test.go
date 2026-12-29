//go:build race

package lru

// raceDetectorOn is true in race builds so interpreted load tests can skip races inside Yaegi.
const raceDetectorOn = true
