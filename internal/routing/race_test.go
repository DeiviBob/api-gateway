//go:build race

package routing

// raceSlowdown scales the time budgets of the tests: the race detector makes code 2 to 20 times slower
// (go.dev/doc/articles/race_detector), and CI only runs with it. RNF-01 itself is the benchmark's.
const raceSlowdown = 10
