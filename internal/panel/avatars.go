package panel

import "math/rand/v2"

// These indices refer to the append-only tables in web/src/subscriptionCats.ts.
const catVariants = 16

type catAvatar struct {
	Pose int `json:"pose"`
	Tone int `json:"tone"`
}

func (a catAvatar) valid() bool {
	return a.Pose >= 0 && a.Pose < catVariants && a.Tone >= 0 && a.Tone < catVariants
}

// Prefer an unused pose and background, then balance reuse. At most 32
// subscriptions share 256 pairs, so an unused pair is always available.
func (c config) newAvatar() *catAvatar {
	var poses, tones [catVariants]int
	used := make(map[catAvatar]bool)
	for _, p := range c.Profiles {
		if a := p.Avatar; a != nil {
			used[*a] = true
			poses[a.Pose]++
			tones[a.Tone]++
		}
	}
	var best catAvatar
	score := 2*len(c.Profiles) + 1
	for _, i := range rand.Perm(catVariants * catVariants) {
		a := catAvatar{Pose: i / catVariants, Tone: i % catVariants}
		if cost := poses[a.Pose] + tones[a.Tone]; !used[a] && cost < score {
			best, score = a, cost
			if cost == 0 {
				break
			}
		}
	}
	return &best
}

// Only 0.1.4 and older profiles have no avatar. Preserve the first browser's
// valid choices before allocating any missing or conflicting combinations.
func (c config) migrateAvatars(legacy map[int]catAvatar) {
	used := make(map[catAvatar]bool)
	for _, p := range c.Profiles {
		if p.Avatar != nil {
			used[*p.Avatar] = true
		}
	}
	for i := range c.Profiles {
		p := &c.Profiles[i]
		if a, ok := legacy[p.ID]; p.Avatar == nil && ok && a.valid() && !used[a] {
			p.Avatar = &a
			used[a] = true
		}
	}
	for i := range c.Profiles {
		if c.Profiles[i].Avatar == nil {
			c.Profiles[i].Avatar = c.newAvatar()
		}
	}
}
