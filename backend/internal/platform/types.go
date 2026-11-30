// Package platform is the only place that talks to the LazyCat system API.
package platform

import "context"

// AppInfo is a simplified view of a PackageManager AppInfo.
type AppInfo struct {
	AppID          string
	Version        string
	Title          string
	Icon           string
	Domain         string
	Owner          string
	DeployID       string
	Subdomain      string
	MultiInstance  bool
	Status         string
	InstanceStatus string
	ErrorReason    string
}

// InstallReq is a request to install or overwrite an LPK.
type InstallReq struct {
	LPKURL   string
	SHA256   string
	PkgID    string
	TmpTitle string
	Wait     bool
}

// TaskInfo is a simplified PendingTaskInfo.
type TaskInfo struct {
	TaskID         string
	Status         string
	TotalSize      int64
	DownloadedSize int64
	Detail         string
}

// UserInfo is a simplified common.UserInfo.
type UserInfo struct {
	UID                     string
	Nickname                string
	Role                    string
	HasAppInstallPermission bool
}

// Provider abstracts the LazyCat gateway so the updater can run in demo mode.
type Provider interface {
	// Kind is "lzc" on a real box or "mock" in demo mode.
	Kind() string
	Ping(ctx context.Context) error
	QueryApplications(ctx context.Context, uid string) ([]AppInfo, error)
	InstallLPK(ctx context.Context, uid string, req InstallReq) (taskID string, err error)
	QueryPendingTask(ctx context.Context, uid, taskID string) (*TaskInfo, error)
	CancelPendingTask(ctx context.Context, uid, taskID string, pause bool) error
	QueryUserInfo(ctx context.Context, uid string) (*UserInfo, error)
	Close() error
}
