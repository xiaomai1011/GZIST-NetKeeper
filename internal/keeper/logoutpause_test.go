package keeper

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/xiaomai1011/GZIST-NetKeeper/internal/portal"
)

// stickyPortal logs out without dropping the connection: the probe afterwards
// still reports "reachable". That is the state the bug report describes.
type stickyPortal struct{ *fakePortal }

func (s stickyPortal) Logout(context.Context, string) error {
	s.logouts++
	return nil
}

// failingLogoutPortal keeps the connection up but reports a failed logout.
type failingLogoutPortal struct{ *fakePortal }

func (f failingLogoutPortal) Logout(context.Context, string) error {
	f.logouts++
	return portal.ErrNoResponse
}

// A probe that finds the network reachable proves reachability, and nothing
// else: the logout pause stays, no credentials are submitted, and the network
// fact is not hidden behind the pause.
func TestProbeOnlineAfterLogoutKeepsPause(t *testing.T) {
	p := &fakePortal{online: true}
	k, c, _ := setup(p, "a")
	k.Portal = stickyPortal{p}
	k.Tick(ctx) // online, keepalive running
	k.handle(ctx, cmdLogout, false)

	s := k.State()
	if s.Pause != PausedByLogout {
		t.Fatalf("pause lost: %+v", s)
	}
	if !s.Online || s.Phase != Online {
		t.Fatalf("a reachable network must be reported as reachable: %+v", s)
	}
	if p.logins != 0 || p.logouts != 1 {
		t.Fatalf("logins=%d logouts=%d", p.logins, p.logouts)
	}

	// Later scheduled probes must not end the pause either.
	c.advance(time.Hour)
	k.Tick(ctx)
	s = k.State()
	if s.Pause != PausedByLogout {
		t.Fatalf("a probe ended the logout pause: %+v", s)
	}
	if p.logins != 0 {
		t.Fatalf("a probe submitted credentials while paused: logins=%d", p.logins)
	}
	if !s.Online || s.Phase != Online {
		t.Fatalf("reachability lost on the second probe: %+v", s)
	}
}

// The independent "last authentication" field says what actually happened,
// while the network field says what the probe measured.
func TestLogoutKeepsAuthTextSeparateFromNetwork(t *testing.T) {
	p := &fakePortal{online: true}
	k, _, _ := setup(p, "a")
	k.Portal = stickyPortal{p}
	k.Tick(ctx)
	k.handle(ctx, cmdLogout, false)

	s := k.State()
	if !strings.Contains(s.Auth, "注销") {
		t.Fatalf("logout result not recorded: %q", s.Auth)
	}
	if !s.Online || s.Phase != Online {
		t.Fatalf("network fact lost: %+v", s)
	}
}

// A successful probe does not disprove a failed logout: its text survives.
func TestFailedLogoutSurvivesALaterOnlineProbe(t *testing.T) {
	p := &fakePortal{online: true}
	k, c, _ := setup(p, "a")
	k.Portal = failingLogoutPortal{p}
	k.Tick(ctx)
	k.handle(ctx, cmdLogout, false)

	if s := k.State(); !strings.Contains(s.LastError, "注销失败") {
		t.Fatalf("logout failure not recorded: %+v", s)
	}
	c.advance(time.Hour)
	k.Tick(ctx)
	s := k.State()
	if !strings.Contains(s.LastError, "注销失败") {
		t.Fatalf("a probe painted over the failed logout: %+v", s)
	}
	if !strings.Contains(s.Auth, "注销失败") {
		t.Fatalf("auth text lost the failed logout: %q", s.Auth)
	}
	if s.Pause != PausedByLogout {
		t.Fatalf("pause lost: %+v", s)
	}
}

// An undetermined network while logged out is reported as undetermined, not as
// offline by evidence and not as online.
func TestProbeUnknownAfterLogoutKeepsPause(t *testing.T) {
	p := &fakePortal{online: true}
	k, c, _ := setup(p, "a")
	k.Tick(ctx)
	k.handle(ctx, cmdLogout, false)

	p.online, p.unknown = false, true
	c.advance(time.Hour)
	k.Tick(ctx)

	s := k.State()
	if s.Pause != PausedByLogout {
		t.Fatalf("pause lost: %+v", s)
	}
	if s.Online || s.Phase != Offline {
		t.Fatalf("an unknown network was reported as online: %+v", s)
	}
	if s.Reason == "" {
		t.Fatalf("the unknown reason was dropped: %+v", s)
	}
	if p.logins != 0 {
		t.Fatalf("probe submitted credentials while paused: logins=%d", p.logins)
	}
}

// A confirmed-unauthenticated probe while logged out submits nothing and keeps
// the pause: the user already said "log me out".
func TestProbeUnauthenticatedAfterLogoutKeepsPause(t *testing.T) {
	p := &fakePortal{online: true}
	k, c, _ := setup(p, "a")
	k.Tick(ctx)
	k.handle(ctx, cmdLogout, false)

	p.online = false
	c.advance(time.Hour)
	k.Tick(ctx)

	s := k.State()
	if s.Pause != PausedByLogout || s.Phase != Offline || s.Online {
		t.Fatalf("%+v", s)
	}
	if p.logins != 0 {
		t.Fatalf("keepalive submitted after a logout: logins=%d", p.logins)
	}
}
