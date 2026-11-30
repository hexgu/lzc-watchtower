package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	lzc "gitee.com/linakesi/lzc-sdk/lang/go"
	"gitee.com/linakesi/lzc-sdk/lang/go/common"
	"gitee.com/linakesi/lzc-sdk/lang/go/sys"

	"google.golang.org/protobuf/types/known/emptypb"
)

// LZCProvider talks to the real lzc-apis socket using the official SDK.
type LZCProvider struct {
	gw *lzc.APIGateway
}

// Connect dials the system API. It fails loudly when the socket or certs are
// unavailable instead of retrying silently.
func Connect(ctx context.Context) (*LZCProvider, error) {
	dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	gw, err := lzc.NewAPIGateway(dctx)
	if err != nil {
		return nil, fmt.Errorf("lzc gateway unavailable (socket/certs): %w", err)
	}
	return &LZCProvider{gw: gw}, nil
}

func (p *LZCProvider) Kind() string { return "lzc" }

func (p *LZCProvider) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := p.gw.Version.Get(ctx, &emptypb.Empty{})
	return err
}

func (p *LZCProvider) QueryApplications(ctx context.Context, uid string) ([]AppInfo, error) {
	ctx = lzc.WithRealUID(ctx, uid)
	resp, err := p.gw.PkgManager.QueryApplication(ctx, &sys.QueryApplicationRequest{
		IgnorePendingPkg: ptr(true),
	})
	if err != nil {
		return nil, err
	}
	out := make([]AppInfo, 0, len(resp.InfoList))
	for _, a := range resp.InfoList {
		out = append(out, AppInfo{
			AppID:          a.Appid,
			Version:        deref(a.Version),
			Title:          deref(a.Title),
			Icon:           deref(a.Icon),
			Domain:         deref(a.Domain),
			Owner:          a.Owner,
			DeployID:       a.DeployId,
			Subdomain:      a.Subdomain,
			MultiInstance:  a.MultiInstance,
			Status:         a.Status.String(),
			InstanceStatus: a.InstanceStatus.String(),
			ErrorReason:    deref(a.ErrorReason),
		})
	}
	return out, nil
}

func (p *LZCProvider) InstallLPK(ctx context.Context, uid string, req InstallReq) (string, error) {
	ctx = lzc.WithRealUID(ctx, uid)
	r := &sys.InstallLPKRequest{LpkUrl: req.LPKURL}
	if req.Wait {
		r.WaitUnitDone = ptr(true)
	} else {
		r.WaitUnitDone = ptr(false)
	}
	if req.SHA256 != "" {
		r.Sha256 = ptr(req.SHA256)
	}
	if req.PkgID != "" {
		r.PkgId = ptr(req.PkgID)
	}
	if req.TmpTitle != "" {
		r.TmpTitle = ptr(req.TmpTitle)
	}
	resp, err := p.gw.PkgManager.InstallLPK(ctx, r)
	if err != nil {
		return "", err
	}
	if resp.TaskInfo == nil {
		return "", errors.New("install returned no task")
	}
	return resp.TaskInfo.TaskId, nil
}

func (p *LZCProvider) QueryPendingTask(ctx context.Context, uid, taskID string) (*TaskInfo, error) {
	ctx = lzc.WithRealUID(ctx, uid)
	resp, err := p.gw.PkgManager.QueryPendingTask(ctx, &sys.QueryPendingTaskRequest{})
	if err != nil {
		return nil, err
	}
	for _, t := range resp.Infos {
		if t.TaskId != taskID {
			continue
		}
		info := &TaskInfo{
			TaskID:         t.TaskId,
			Status:         t.Status.String(),
			DownloadedSize: int64(t.DownloadedSize),
			Detail:         deref(t.Detail),
		}
		if t.TotalSize != nil {
			info.TotalSize = int64(*t.TotalSize)
		}
		return info, nil
	}
	return nil, nil
}

func (p *LZCProvider) CancelPendingTask(ctx context.Context, uid, taskID string, pause bool) error {
	ctx = lzc.WithRealUID(ctx, uid)
	_, err := p.gw.PkgManager.CancelPendingTask(ctx, &sys.CancelPendingTaskRequest{TaskId: taskID, OnlyPause: pause})
	return err
}

func (p *LZCProvider) QueryUserInfo(ctx context.Context, uid string) (*UserInfo, error) {
	resp, err := p.gw.Users.QueryUserInfo(ctx, &common.UserID{Uid: uid})
	if err != nil {
		return nil, err
	}
	return &UserInfo{
		UID:                     resp.Uid,
		Nickname:                resp.Nickname,
		Role:                    strings.TrimPrefix(resp.Role.String(), "ROLE_"),
		HasAppInstallPermission: resp.HasAppInstallPermission,
	}, nil
}

func (p *LZCProvider) Close() error { return p.gw.Close() }

func ptr[T any](v T) *T { return &v }

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
