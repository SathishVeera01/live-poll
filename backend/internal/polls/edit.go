package polls

// A revision belongs to one ballot. Other voters never invalidate it.
func (p poll) revision() string {
	if len(p.Voters) == 0 {
		return ""
	}
	if p.Voters[0].Revision == "" {
		return "legacy"
	} // M5 ballots predate revisions
	return p.Voters[0].Revision
}
