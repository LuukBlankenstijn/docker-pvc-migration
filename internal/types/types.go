package types

type DockerVolumeInfo struct {
	Name       string
	Mountpoint string
	Size       int64
	SizeHuman  string
}

type PVCInfo struct {
	Name           string
	Namespace      string
	RequestedSize  string
	MatchedVolume  *DockerVolumeInfo
	NewSize        string
	AccessMode     string   // ReadWriteOnce or ReadWriteMany
	IsShared       bool     // Whether volume is shared by multiple services
	UsedByServices []string // Services that use this volume
}
