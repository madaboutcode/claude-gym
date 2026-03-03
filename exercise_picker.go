package main

import "math/rand/v2"

// fallbackExercise is returned when no suitable exercise can be found.
var fallbackExercise = ExerciseConfig{
	Name:               "Stand Up & Stretch",
	AnimRow:            0,
	Reps:               "",
	Category:           "stand-up",
	Intensity:          "gentle",
	DurationSeconds:    60,
	IsMicrobreak:       true,
	BubbleTextOverride: "Stand up! Reach for the ceiling, hold 10s.",
}

// ExercisePicker selects exercises based on break type, profile, and history.
// Progressive: tracks categories done today, prefers uncovered categories,
// avoids repeating the last 2 exercises.
type ExercisePicker struct {
	exercises         []ExerciseConfig
	recentIndices     []int           // last 2 exercise indices picked
	coveredCategories map[string]bool // categories exercised today
}

// NewExercisePicker creates a new ExercisePicker with the given exercise list.
func NewExercisePicker(exercises []ExerciseConfig) *ExercisePicker {
	return &ExercisePicker{
		exercises:         exercises,
		coveredCategories: make(map[string]bool),
	}
}

// Pick selects an exercise based on break type and user profile.
//
// Selection logic:
//  1. Filter by IsMicrobreak / Category based on BreakType.
//  2. Filter by Intensity based on profile ("gentle", "moderate", "active").
//  3. Prefer exercises from uncovered categories.
//  4. Exclude recently picked exercises (last 2).
//  5. Progressively widen if the preferred set is empty.
//  6. Pick randomly from the final candidate list.
//  7. Record the pick in recentIndices and coveredCategories.
func (p *ExercisePicker) Pick(breakType BreakType, profile string) ExerciseConfig {
	if len(p.exercises) == 0 {
		return fallbackExercise
	}

	// Step 1 + 2: apply break-type and intensity filters, collecting global indices.
	typeFiltered := p.filterByBreakType(breakType)
	intensityFiltered := p.filterByIntensity(typeFiltered, profile)

	if len(intensityFiltered) == 0 {
		// Nothing matches at all — fall through to ultimate fallback.
		return fallbackExercise
	}

	// Step 3: prefer uncovered categories.
	preferred := p.preferUncovered(intensityFiltered)

	// Step 4: exclude recent from preferred set.
	nonRecent := p.excludeRecent(preferred)

	// Determine candidate list via progressive widening.
	var candidates []int
	switch {
	case len(nonRecent) > 0:
		// Best case: uncovered category, not recently done.
		candidates = nonRecent
	case len(preferred) > 0:
		// Allow recent, but still prefer uncovered categories.
		candidates = preferred
	case len(p.excludeRecent(intensityFiltered)) > 0:
		// Allow any category (covered or not), exclude recent.
		candidates = p.excludeRecent(intensityFiltered)
	case len(intensityFiltered) > 0:
		// Allow any category, allow recent.
		candidates = intensityFiltered
	default:
		return fallbackExercise
	}

	// Step 6: pick randomly.
	idx := candidates[rand.IntN(len(candidates))]

	// Step 7: update history.
	p.recentIndices = append(p.recentIndices, idx)
	if len(p.recentIndices) > 2 {
		p.recentIndices = p.recentIndices[len(p.recentIndices)-2:]
	}
	if cat := p.exercises[idx].Category; cat != "" {
		p.coveredCategories[cat] = true
	}

	return p.exercises[idx]
}

// ResetDaily clears the covered-category map for a new day.
// recentIndices are intentionally preserved to avoid an immediate repeat at day boundary.
func (p *ExercisePicker) ResetDaily() {
	p.coveredCategories = make(map[string]bool)
}

// filterByBreakType returns global indices of exercises matching the break type.
func (p *ExercisePicker) filterByBreakType(breakType BreakType) []int {
	var out []int
	for i, ex := range p.exercises {
		switch breakType {
		case BreakMicrobreak:
			if ex.IsMicrobreak {
				out = append(out, i)
			}
		case BreakFull:
			if !ex.IsMicrobreak {
				out = append(out, i)
			}
		case BreakStandUp:
			if ex.Category == "stand-up" {
				out = append(out, i)
			}
		default:
			// BreakNone or unknown: include everything.
			out = append(out, i)
		}
	}
	return out
}

// filterByIntensity narrows a candidate index list by the user's profile.
func (p *ExercisePicker) filterByIntensity(indices []int, profile string) []int {
	var out []int
	for _, i := range indices {
		ex := p.exercises[i]
		switch profile {
		case "gentle":
			if ex.Intensity == "gentle" {
				out = append(out, i)
			}
		case "moderate":
			if ex.Intensity == "gentle" || ex.Intensity == "moderate" {
				out = append(out, i)
			}
		default: // "active" or anything else: all intensities
			out = append(out, i)
		}
	}
	return out
}

// preferUncovered returns the subset of indices whose category has not yet been covered today.
// If none are uncovered, it returns the full input slice.
func (p *ExercisePicker) preferUncovered(indices []int) []int {
	var uncovered []int
	for _, i := range indices {
		if !p.coveredCategories[p.exercises[i].Category] {
			uncovered = append(uncovered, i)
		}
	}
	if len(uncovered) > 0 {
		return uncovered
	}
	return indices
}

// excludeRecent returns the subset of indices not in p.recentIndices.
func (p *ExercisePicker) excludeRecent(indices []int) []int {
	var out []int
	for _, i := range indices {
		recent := false
		for _, r := range p.recentIndices {
			if i == r {
				recent = true
				break
			}
		}
		if !recent {
			out = append(out, i)
		}
	}
	return out
}
