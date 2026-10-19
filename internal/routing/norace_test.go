//go:build !race

package routing

// raceSlowdown is 1 without the race detector: the budgets of RNF-01 apply as written.
const raceSlowdown = 1
