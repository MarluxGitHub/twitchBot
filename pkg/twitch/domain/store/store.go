// Package store provides small file-backed persistence for bot state that must
// survive restarts (counters now; custom commands and quotes later).
//
// Each aggregate gets its own narrow interface so the JSON-backed
// implementations can later be swapped for SQLite without a god-interface
// rewrite. Implementations keep an in-memory cache as the source of truth and
// flush to disk atomically (temp file + rename) on every mutation.
package store

// CounterStore persists named integer counters (e.g. a death counter).
type CounterStore interface {
	// Get returns the current value of name (0 if it does not exist).
	Get(name string) int
	// Set replaces name's value and persists, returning the stored value.
	Set(name string, value int) (int, error)
	// Add changes name's value by delta and persists, returning the new value.
	Add(name string, delta int) (int, error)
	// Snapshot returns a copy of all counters for state hydration.
	Snapshot() map[string]int
}
