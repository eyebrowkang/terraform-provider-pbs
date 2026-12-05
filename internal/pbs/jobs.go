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

// SyncJob is a sync job, /config/sync/{id}: it pulls backups from a remote or another local
// datastore into store, or pushes them from store to a remote. The API can't clear
// resync-corrupt, so it's never cleared: it's set to false instead.
type SyncJob struct {
	ID             string   `json:"id"`
	Store          string   `json:"store"`
	NS             *string  `json:"ns,omitempty"`
	SyncDirection  *string  `json:"sync-direction,omitempty"`
	Remote         *string  `json:"remote,omitempty"`
	RemoteStore    string   `json:"remote-store"`
	RemoteNS       *string  `json:"remote-ns,omitempty"`
	Owner          *string  `json:"owner,omitempty"`
	Schedule       *string  `json:"schedule,omitempty"`
	Comment        *string  `json:"comment,omitempty"`
	MaxDepth       *int64   `json:"max-depth,omitempty"`
	GroupFilter    []string `json:"group-filter,omitempty"`
	TransferLast   *int64   `json:"transfer-last,omitempty"`
	RemoveVanished *bool    `json:"remove-vanished,omitempty"`
	EncryptedOnly  *bool    `json:"encrypted-only,omitempty"`
	VerifiedOnly   *bool    `json:"verified-only,omitempty"`
	ResyncCorrupt  *bool    `json:"resync-corrupt,omitempty" pbs:"keep"`
	RunOnMount     *bool    `json:"run-on-mount,omitempty"`
	UnmountOnDone  *bool    `json:"unmount-on-done,omitempty"`
	RateIn         *string  `json:"rate-in,omitempty"`
	BurstIn        *string  `json:"burst-in,omitempty"`
	RateOut        *string  `json:"rate-out,omitempty"`
	BurstOut       *string  `json:"burst-out,omitempty"`
	WorkerThreads  *int64   `json:"worker-threads,omitempty"`
}

// SyncJobs are the sync jobs.
func (c *Client) SyncJobs() Section[SyncJob] {
	return newSection[SyncJob](c, "/config/sync", "id")
}
