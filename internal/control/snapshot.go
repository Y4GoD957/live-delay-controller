package control

// Link is the connection state of one destination.
type Link struct {
	ID, Name, State string
}

// Snapshot is what changes worth telling the user about are derived from. It is
// cheaper than Status: it does not touch the credential store.
type Snapshot struct {
	Delay          DelayStatus
	Publishing     bool
	OBSConnected   bool
	OutputsRunning bool
	Links          []Link
}

// Snapshot returns the current state.
func (c *Controller) Snapshot() Snapshot {
	s := Snapshot{
		Delay:          c.Delay(),
		Publishing:     c.pipeline.Ingest.Status().Publishing,
		OBSConnected:   c.obs.Status().Connected,
		OutputsRunning: c.Broadcasting(),
	}
	names := map[string]string{}
	for _, p := range c.Platforms() {
		names[p.ID] = p.Name
	}
	for _, o := range c.pipeline.Outputs.Statuses() {
		s.Links = append(s.Links, Link{ID: o.ID, Name: names[o.ID], State: string(o.State)})
	}
	return s
}
