package convert

// Victoria 3's rules lean on how many people can read. The converted people read
// as well as in EU5, and by 1837 that can be three quarters of them, where the
// game counts on one in five. With LiteracyEffects = adapted, the default, the
// rules are turned down to match (output/literacy.go).

// readers measures which part of the converted people can read at the start.
func (c *converter) readers() {
	if c.opt.LiteracyEffects == "vanilla" {
		return
	}
	read, all := 0.0, 0.0
	for _, st := range sortedKeys(c.w.Regions) {
		for _, tag := range sortedKeys(c.w.Regions[st]) {
			// nations that aren't from EU5 get the game's own literacy
			if cc := c.w.Countries[tag]; cc != nil && cc.Kind == "converted" {
				n := float64(c.w.Regions[st][tag].Total)
				read += n * cc.Literacy / 100
				all += n
			}
		}
	}
	if all > 0 {
		c.w.Readers = read / all
	}
}
