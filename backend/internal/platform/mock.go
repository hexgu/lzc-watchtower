package platform

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type mockTask struct {
	id       string
	created  time.Time
	pkgID    string
	canceled bool
}

// MockProvider is an in-memory stand-in used by -demo mode.
type MockProvider struct {
	mu    sync.Mutex
	apps  []AppInfo
	tasks map[string]*mockTask
	now   func() time.Time
}

// NewMock returns a provider seeded with a handful of plausible apps.
func NewMock() *MockProvider {
	return &MockProvider{
		now: time.Now,
		apps: []AppInfo{
			{AppID: "cloud.lazycat.app.qbittorrent", Version: "5.2.2", Title: "qBittorrent", Owner: "uid-admin", DeployID: "d-qbit", Subdomain: "qbit", Status: "Installed", InstanceStatus: "Status_Running"},
			{AppID: "cloud.lazycat.app.immich", Version: "1.119.0", Title: "Immich", Owner: "uid-admin", DeployID: "d-immich", Subdomain: "photos", Status: "Installed", InstanceStatus: "Status_Running"},
			{AppID: "cloud.lazycat.app.gitea", Version: "1.22.3", Title: "Gitea", Owner: "uid-alice", DeployID: "d-gitea", Subdomain: "git", Status: "Installed", InstanceStatus: "Status_Running"},
			{AppID: "cloud.lazycat.app.vaultwarden", Version: "1.32.1", Title: "Vaultwarden", Owner: "uid-admin", DeployID: "d-vault", Subdomain: "vault", Status: "Installed", InstanceStatus: "Status_Running"},
			{AppID: "cloud.lazycat.app.jellyfin", Version: "10.10.3", Title: "Jellyfin", Owner: "uid-admin", DeployID: "d-jelly", Subdomain: "media", MultiInstance: true, Status: "Installed", InstanceStatus: "Status_Running"},
			{AppID: "cloud.lazycat.app.watchtower", Version: "0.3.2", Title: "懒猫应用更新器", Owner: "uid-admin", DeployID: "d-self", Subdomain: "updater", Status: "Installed", InstanceStatus: "Status_Running"},
			{AppID: "cloud.lazycat.app.kavita", Version: "0.8.4", Title: "Kavita", Owner: "uid-admin", DeployID: "d-kavita", Subdomain: "read", Status: "Installed", InstanceStatus: "Status_Running"},
			{AppID: "cloud.lazycat.app.photoprism", Version: "240915", Title: "PhotoPrism", Owner: "uid-admin", DeployID: "d-photo", Subdomain: "prism", Status: "Installed", InstanceStatus: "Status_Running"},
			{AppID: "cloud.lazycat.app.transmission", Version: "4.1.4", Title: "Transmission", Owner: "uid-admin", DeployID: "d-trans", Subdomain: "trans", Status: "Installed", InstanceStatus: "Status_Running"},
		},
		tasks: map[string]*mockTask{},
	}
}

func (m *MockProvider) Kind() string { return "mock" }

func (m *MockProvider) Ping(ctx context.Context) error { return nil }

func (m *MockProvider) QueryApplications(ctx context.Context, uid string) ([]AppInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]AppInfo(nil), m.apps...), nil
}

func (m *MockProvider) InstallLPK(ctx context.Context, uid string, req InstallReq) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := fmt.Sprintf("task-%d", len(m.tasks)+1)
	m.tasks[id] = &mockTask{id: id, created: m.now(), pkgID: req.PkgID}
	return id, nil
}

func (m *MockProvider) QueryPendingTask(ctx context.Context, uid, taskID string) (*TaskInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok {
		return nil, nil
	}
	if t.canceled {
		return &TaskInfo{TaskID: taskID, Status: "PAUSED", Detail: "canceled by operator"}, nil
	}
	elapsed := m.now().Sub(t.created)
	steps := []struct {
		at     time.Duration
		status string
		detail string
	}{
		{0, "CREATING", "preparing install"},
		{1 * time.Second, "DOWNLOADING", "downloading lpk"},
		{3 * time.Second, "IMAGE_PULLING", "pulling image layers"},
		{7 * time.Second, "INSTALLING", "recreating containers"},
		{11 * time.Second, "INSTALL_OK", "install complete"},
	}
	cur := steps[0]
	for _, s := range steps {
		if elapsed >= s.at {
			cur = s
		}
	}
	return &TaskInfo{TaskID: taskID, Status: cur.status, TotalSize: 42 << 20, DownloadedSize: 42 << 20, Detail: cur.detail}, nil
}

func (m *MockProvider) CancelPendingTask(ctx context.Context, uid, taskID string, pause bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.tasks[taskID]; ok {
		t.canceled = true
	}
	return nil
}

func (m *MockProvider) QueryUserInfo(ctx context.Context, uid string) (*UserInfo, error) {
	return &UserInfo{UID: uid, Nickname: "Administrator", Role: "ADMIN", HasAppInstallPermission: true}, nil
}

func (m *MockProvider) Close() error { return nil }
