// Package model holds the domain types shared by the store, engine and API.
package model

// App is a discovered application instance and its support verdict.
type App struct {
	PkgID         string `json:"pkgId"`
	Version       string `json:"version"`
	OwnerUID      string `json:"ownerUid"`
	Title         string `json:"title"`
	Icon          string `json:"icon"`
	DeployID      string `json:"deployId"`
	MultiInstance bool   `json:"multiInstance"`
	Subdomain     string `json:"subdomain"`
	Domain        string `json:"domain"`
	// Homepage comes from package.yml; ReleaseRepo is a manual override.
	Homepage          string `json:"homepage"`
	ReleaseRepo       string `json:"releaseRepo"`
	LPKPath           string `json:"-"`
	LPKSHA256         string `json:"lpkSha256"`
	Format            string `json:"format"`
	Signed            bool   `json:"signed"`
	Supported         bool   `json:"supported"`
	UnsupportedReason string `json:"unsupportedReason,omitempty"`
	LastSeenAt        int64  `json:"lastSeenAt"`
	LastCheckAt       int64  `json:"lastCheckAt"`
	NextCheckAt       int64  `json:"nextCheckAt"`
}

// Image is a tracked container reference inside an application's LPK.
type Image struct {
	ID      int64  `json:"id"`
	PkgID   string `json:"pkgId"`
	Service string `json:"service"`
	// Location is where the reference lives: manifest | compose_override | application.
	Location      string `json:"location"`
	OriginRef     string `json:"originRef"`
	CurrentRef    string `json:"currentRef"`
	CurrentTag    string `json:"currentTag"`
	CurrentDigest string `json:"currentDigest"`
	CheckRepo     string `json:"checkRepo"`
	// CheckTag is the upstream tag to follow when it differs from CurrentTag
	// (source overrides). The LPK keeps CurrentTag until an update applies.
	CheckTag string `json:"checkTag,omitempty"`
	PullRef  string `json:"pullRef"`
	// Policy is one of channel | digest | semver | regex | pinned.
	Policy         string `json:"policy"`
	PolicyJSON     string `json:"policyJson,omitempty"`
	SourceOverride bool   `json:"sourceOverride"`
	VersionSource  bool   `json:"versionSource"`
	Enabled        bool   `json:"enabled"`
	AutoApply      bool   `json:"autoApply"`
	LatestRef      string `json:"latestRef,omitempty"`
	LatestDigest   string `json:"latestDigest,omitempty"`
	Status         string `json:"status"`
	Error          string `json:"error,omitempty"`
	LastChecked    int64  `json:"lastCheckedAt"`
}

// Update is a candidate upgrade for one application.
type Update struct {
	ID             string `json:"id"`
	PkgID          string `json:"pkgId"`
	Title          string `json:"title,omitempty"`
	State          string `json:"state"`
	FromVersion    string `json:"fromVersion"`
	ToVersion      string `json:"toVersion"`
	ChangesJSON    string `json:"changesJson"`
	LPKPath        string `json:"-"`
	LPKSHA256      string `json:"lpkSha256,omitempty"`
	PlatformTaskID string `json:"platformTaskId,omitempty"`
	Error          string `json:"error,omitempty"`
	CreatedAt      int64  `json:"createdAt"`
	UpdatedAt      int64  `json:"updatedAt"`
	ApprovedAt     int64  `json:"approvedAt,omitempty"`
	AppliedAt      int64  `json:"appliedAt,omitempty"`
	VerifiedAt     int64  `json:"verifiedAt,omitempty"`
	ActorUID       string `json:"actorUid,omitempty"`
}

// Task mirrors a platform PendingTask.
type Task struct {
	ID             string `json:"id"`
	UpdateID       string `json:"updateId"`
	PlatformTaskID string `json:"platformTaskId"`
	State          string `json:"state"`
	Status         string `json:"status"`
	TotalSize      int64  `json:"totalSize"`
	DownloadedSize int64  `json:"downloadedSize"`
	Detail         string `json:"detail,omitempty"`
	StartedAt      int64  `json:"startedAt"`
	FinishedAt     int64  `json:"finishedAt,omitempty"`
}

// Audit records an operator action.
type Audit struct {
	ID         int64  `json:"id"`
	At         int64  `json:"at"`
	ActorUID   string `json:"actorUid"`
	Action     string `json:"action"`
	Target     string `json:"target"`
	DetailJSON string `json:"detailJson,omitempty"`
}

// ImageChange is one entry in an update's diff.
type ImageChange struct {
	Service    string `json:"service"`
	Location   string `json:"location"`
	FromRef    string `json:"fromRef"`
	ToRef      string `json:"toRef"`
	FromDigest string `json:"fromDigest,omitempty"`
	ToDigest   string `json:"toDigest,omitempty"`
	MajorJump  bool   `json:"majorJump"`
	Breaking   string `json:"breaking,omitempty"`
}

// Changes is the JSON payload stored in Update.ChangesJSON.
type Changes struct {
	Images      []ImageChange `json:"images"`
	FromVersion string        `json:"fromVersion"`
	ToVersion   string        `json:"toVersion"`
	VersionNote string        `json:"versionNote,omitempty"`
}

// Update state machine values.
const (
	StateIdle        = "IDLE"
	StateChecking    = "CHECKING"
	StateUpToDate    = "UP_TO_DATE"
	StateAvailable   = "AVAILABLE"
	StateUnsupported = "UNSUPPORTED"
	StateCheckError  = "CHECK_ERROR"
	StateApproved    = "APPROVED"
	StateDismissed   = "DISMISSED"
	StateBuilding    = "BUILDING"
	StateBuilt       = "BUILT"
	StateInstalling  = "INSTALLING"
	StateVerifying   = "VERIFYING"
	StateDone        = "DONE"
	StateDegraded    = "DEGRADED"
	StateCanceled    = "CANCELED"
	StateFailed      = "FAILED"
)
