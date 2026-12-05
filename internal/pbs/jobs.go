package pbs

// PruneJob is a prune job, /config/prune/{id}.
type PruneJob struct {
	ID          string  `json:"id"`
	Store       string  `json:"store"`
	Schedule    string  `json:"schedule"`
	Comment     *string `json:"comment,omitempty"`
	Disable     *bool   `json:"disable,omitempty"`
	NS          *string `json:"ns,omitempty"`
	MaxDepth    *int64  `json:"max-depth,omitempty"`
	KeepLast    *int64  `json:"keep-last,omitempty"`
	KeepHourly  *int64  `json:"keep-hourly,omitempty"`
	KeepDaily   *int64  `json:"keep-daily,omitempty"`
	KeepWeekly  *int64  `json:"keep-weekly,omitempty"`
	KeepMonthly *int64  `json:"keep-monthly,omitempty"`
	KeepYearly  *int64  `json:"keep-yearly,omitempty"`
}

// PruneJobs are the prune jobs.
func (c *Client) PruneJobs() Section[PruneJob] {
	return newSection[PruneJob](c, "/config/prune", "id")
}

// VerifyJob is a verify job, /config/verify/{id}.
type VerifyJob struct {
	ID             string  `json:"id"`
	Store          string  `json:"store"`
	Schedule       *string `json:"schedule,omitempty"`
	Comment        *string `json:"comment,omitempty"`
	IgnoreVerified *bool   `json:"ignore-verified,omitempty"`
	OutdatedAfter  *int64  `json:"outdated-after,omitempty"`
	NS             *string `json:"ns,omitempty"`
	MaxDepth       *int64  `json:"max-depth,omitempty"`
	ReadThreads    *int64  `json:"read-threads,omitempty"`
	VerifyThreads  *int64  `json:"verify-threads,omitempty"`
}

// VerifyJobs are the verify jobs.
func (c *Client) VerifyJobs() Section[VerifyJob] {
	return newSection[VerifyJob](c, "/config/verify", "id")
}
