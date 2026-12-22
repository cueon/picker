package situation

import (
	"sort"
	"time"
)

// MaxLead is the longest lead an item may have, so a typo in the data file
// cannot put a reminder a year before the day.
const MaxLead = 90

// Step is one thing to get on one day.
type Step struct {
	Date time.Time // a calendar day (midnight UTC), Lead days before the anchor day
	Item Item
}

// Schedule lays the items of a result on the calendar, counting back from the
// anchor day. Items that are needed first come first; items with the same lead
// keep the order of the checklist. The date is taken as a calendar day, so the
// time of day and the zone it was given in do not move it.
func Schedule(res Result, anchor time.Time) []Step {
	day := time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 0, 0, 0, 0, time.UTC)
	steps := make([]Step, 0, len(res.Items))
	for _, it := range res.Items {
		steps = append(steps, Step{Date: day.AddDate(0, 0, -it.Lead), Item: it})
	}
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].Date.Before(steps[j].Date) })
	return steps
}
