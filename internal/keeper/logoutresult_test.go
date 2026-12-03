package keeper

import (
	"errors"
	"strings"
	"testing"

	"github.com/xiaomai1011/GZIST-NetKeeper/internal/portal"
)

// The logout result is the newest fact about this device. A login that failed
// with ret_code=8 leaves a code, its advice and possibly a routing notice in the
// state; a logout that follows must clear them instead of letting them stand in
// for its own result.
func TestSuccessfulLogoutClearsStaleLoginErrorCode(t *testing.T) {
	p := &fakePortal{results: []portal.Result{{RetCode: 8}}}
	k, _, _ := setup(p, "a")
	k.login(ctx, false)

	before := k.State()
	if before.RetCode != 8 || before.LastError == "" || before.Pause != PausedByServer {
		t.Fatalf("precondition: the login failure was not recorded: %+v", before)
	}

	k.logout(ctx)

	after := k.State()
	if after.RetCode != 0 {
		t.Errorf("an old ret_code survived a successful logout: %d", after.RetCode)
	}
	if after.LastError != "" {
		t.Errorf("old login advice survived a successful logout: %q", after.LastError)
	}
	if strings.Contains(after.Auth, "ret_code") || after.Auth != "已注销（用户主动注销）" {
		t.Errorf("the auth line does not report this logout: %q", after.Auth)
	}
	if after.Pause != PausedByLogout || after.Phase == Online {
		t.Errorf("the logout result is not visible: %+v", after)
	}
}

// A failed logout has no login error code of its own. It must not be filled in
// by the code of an earlier login, and it must not read as a success.
func TestFailedLogoutReportsOnlyItsOwnResult(t *testing.T) {
	p := &fakePortal{
		results:   []portal.Result{{RetCode: 2}},
		logoutErr: errors.New("portal did not answer"),
	}
	k, _, _ := setup(p, "a")
	k.login(ctx, false)
	if s := k.State(); s.RetCode != 2 {
		t.Fatalf("precondition: %+v", s)
	}

	k.logout(ctx)

	s := k.State()
	if !strings.HasPrefix(s.LastError, "注销失败: ") {
		t.Fatalf("the failed logout is not visible: %q", s.LastError)
	}
	if s.RetCode != 0 {
		t.Errorf("an old login code is standing in for the logout result: %d", s.RetCode)
	}
	if !strings.Contains(s.Auth, "注销失败") || strings.Contains(s.Auth, "已注销") {
		t.Errorf("the auth line claims success: %q", s.Auth)
	}
	if p.logouts != 1 {
		t.Errorf("logout calls = %d, want 1", p.logouts)
	}
}

// A reachable network after a failed logout is exactly that: the network is up.
// It is not evidence that the session ended, so the pause and the failure both
// survive the probe.
func TestFailedLogoutKeepsPauseAndFailureOnReachableNetwork(t *testing.T) {
	p := &fakePortal{online: true, logoutErr: errors.New("portal did not answer")}
	k, _, _ := setup(p, "a")

	k.logout(ctx)

	s := k.State()
	if !s.Online {
		t.Errorf("the probe found a reachable network but it is not recorded: %+v", s)
	}
	if s.Pause != PausedByLogout {
		t.Errorf("a reachable network lifted the logout pause: %+v", s)
	}
	if !strings.HasPrefix(s.LastError, "注销失败: ") {
		t.Errorf("the failed logout was painted over: %q", s.LastError)
	}
	if p.logins != 0 {
		t.Errorf("a paused keepalive submitted credentials: logins=%d", p.logins)
	}
}
