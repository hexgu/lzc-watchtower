package platform

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	lzc "gitee.com/linakesi/lzc-sdk/lang/go"
	"gitee.com/linakesi/lzc-sdk/lang/go/common"
	"gitee.com/linakesi/lzc-sdk/lang/go/sys"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type fakeSys struct {
	sys.UnimplementedPackageManagerServer
	installed int
	canceled  string
}

func (f *fakeSys) QueryApplication(ctx context.Context, in *sys.QueryApplicationRequest) (*sys.QueryApplicationResponse, error) {
	ver := "1.2.3"
	title := "Demo"
	icon := "https://example/icon.png"
	domain := "demo.example"
	return &sys.QueryApplicationResponse{InfoList: []*sys.AppInfo{{
		Appid:          "cloud.lazycat.app.demo",
		Status:         sys.AppStatus_Installed,
		InstanceStatus: sys.InstanceStatus_Status_Running,
		Version:        &ver,
		Title:          &title,
		Icon:           &icon,
		Domain:         &domain,
		Owner:          "uid-admin",
		DeployId:       "deploy-1",
		Subdomain:      "demo",
	}}}, nil
}

func (f *fakeSys) InstallLPK(ctx context.Context, in *sys.InstallLPKRequest) (*sys.InstallLPKResponse, error) {
	if in.LpkUrl == "" || in.Sha256 == nil || *in.Sha256 == "" {
		return &sys.InstallLPKResponse{}, nil
	}
	if in.WaitUnitDone != nil && *in.WaitUnitDone {
		return &sys.InstallLPKResponse{}, nil
	}
	f.installed++
	return &sys.InstallLPKResponse{TaskInfo: &sys.PendingTaskInfo{TaskId: "task-1"}}, nil
}

func (f *fakeSys) QueryPendingTask(ctx context.Context, in *sys.QueryPendingTaskRequest) (*sys.QueryPendingTaskResponse, error) {
	total := uint64(100)
	detail := "pulling"
	return &sys.QueryPendingTaskResponse{Infos: []*sys.PendingTaskInfo{
		{TaskId: "other", Status: sys.PendingTaskInfo_CREATING},
		{TaskId: "task-1", Status: sys.PendingTaskInfo_INSTALL_OK, TotalSize: &total, DownloadedSize: 100, Detail: &detail},
	}}, nil
}

func (f *fakeSys) CancelPendingTask(ctx context.Context, in *sys.CancelPendingTaskRequest) (*sys.CancelPendingTaskResponse, error) {
	f.canceled = in.TaskId
	return &sys.CancelPendingTaskResponse{}, nil
}

type fakeUsers struct {
	common.UnimplementedUserManagerServer
}

func (f *fakeUsers) QueryUserInfo(ctx context.Context, in *common.UserID) (*common.UserInfo, error) {
	return &common.UserInfo{Uid: in.Uid, Nickname: "Admin", Role: common.Role_ROLE_ADMIN, HasAppInstallPermission: true}, nil
}

type fakeVersion struct {
	sys.UnimplementedVersionInfoServiceServer
}

func (f *fakeVersion) Get(ctx context.Context, in *emptypb.Empty) (*sys.VersionInfo, error) {
	return &sys.VersionInfo{}, nil
}

func writeCertPair(t *testing.T) (ca, cert, key string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ca = filepath.Join(dir, "box.crt")
	cert = filepath.Join(dir, "app.crt")
	key = filepath.Join(dir, "app.key")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	for path, data := range map[string][]byte{ca: certPEM, cert: certPEM, key: keyPEM} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func startFakeAPI(t *testing.T) (*fakeSys, string) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	fs := &fakeSys{}
	sys.RegisterPackageManagerServer(srv, fs)
	common.RegisterUserManagerServer(srv, &fakeUsers{})
	sys.RegisterVersionInfoServiceServer(srv, &fakeVersion{})
	go srv.Serve(lis)
	t.Cleanup(srv.Stop)
	return fs, lis.Addr().String()
}

func TestLZCProviderAgainstFakeGateway(t *testing.T) {
	_, addr := startFakeAPI(t)
	ca, cert, key := writeCertPair(t)
	oldCA, oldCert, oldKey := lzc.CAPath, lzc.APPCertPath, lzc.APPKeyPath
	defer func() { lzc.CAPath, lzc.APPCertPath, lzc.APPKeyPath = oldCA, oldCert, oldKey }()
	lzc.CAPath, lzc.APPCertPath, lzc.APPKeyPath = ca, cert, key
	t.Setenv("LZCAPP_API_GATEWAY_ADDRESS", addr)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p, err := Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	if p.Kind() != "lzc" {
		t.Fatalf("kind = %s", p.Kind())
	}
	if err := p.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}

	apps, err := p.QueryApplications(ctx, "uid-admin")
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 {
		t.Fatalf("apps = %d", len(apps))
	}
	a := apps[0]
	if a.AppID != "cloud.lazycat.app.demo" || a.Version != "1.2.3" || a.Owner != "uid-admin" ||
		a.DeployID != "deploy-1" || a.Status != "Installed" || a.InstanceStatus != "Status_Running" {
		t.Fatalf("app = %+v", a)
	}

	taskID, err := p.InstallLPK(ctx, "uid-admin", InstallReq{LPKURL: "http://x/y.lpk", SHA256: "abc", PkgID: a.AppID})
	if err != nil {
		t.Fatal(err)
	}
	if taskID != "task-1" {
		t.Fatalf("task = %q", taskID)
	}

	info, err := p.QueryPendingTask(ctx, "uid-admin", "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if info == nil || info.Status != "INSTALL_OK" || info.TotalSize != 100 || info.Detail != "pulling" {
		t.Fatalf("task info = %+v", info)
	}

	if err := p.CancelPendingTask(ctx, "uid-admin", "task-1", false); err != nil {
		t.Fatal(err)
	}

	ui, err := p.QueryUserInfo(ctx, "uid-admin")
	if err != nil {
		t.Fatal(err)
	}
	if ui.Role != "ADMIN" || !ui.HasAppInstallPermission {
		t.Fatalf("user = %+v", ui)
	}
}
