package remotes

type AddRemoteDTO struct {
	Host      string `json:"host"`
	HostUser  string `json:"host_user"`
	HostPort  int32  `json:"host_port"`
	BasePath  string `json:"base_path"`
	PublicKey string `json:"public_key"`
	// QuotaBytes is how much clocess may store on this server; required for add_remote.
	QuotaBytes int64 `json:"quota_bytes"`
}

type EditRemoteDTO struct {
	RemoteID   int32 `json:"remote_id"`
	QuotaBytes int64 `json:"quota_bytes"`
}

type RemoteIDDTO struct {
	RemoteID int32 `json:"remote_id"`
}
