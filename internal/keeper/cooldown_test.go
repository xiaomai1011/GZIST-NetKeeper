package keeper

import (
	"testing"
	"time"

	"github.com/xiaomai1011/GZIST-NetKeeper/internal/portal"
)

// A portal-confirmed login that is only waiting for the network to route sets a
// submit cooldown while Failures stays at zero. The cooldown belongs to the
// deadline, not to the failure counter: a plain click must neither resubmit
// inside it nor shorten or clear it.
func TestManualClickHonoursCooldownWithoutFailures(t *testing.T) {
	p := &fakePortal{results: []portal.Result{{OK: true, Warn: "等待生效"}}}
	k, c, _ := setup(p, "a")
	k.login(ctx, false) // automatic attempt: confirmed by the portal, routing pending

	before := k.State()
	if before.Failures != 0 {
		t.Fatalf("precondition: a routing wait must not count as a failure: %+v", before)
	}
	if before.NextRetry.IsZero() || !before.NextRetry.After(c.now()) {
		t.Fatalf("precondition: no cooldown to honour: %+v", before)
	}

	c.advance(time.Second)
	k.handle(ctx, cmdLogin, false) // the user clicks "立即登录"

	if p.logins != 1 {
		t.Fatalf("click resubmitted inside the cooldown: logins=%d", p.logins)
	}
	after := k.State()
	if !after.NextRetry.Equal(before.NextRetry) {
		t.Fatalf("click moved the cooldown: %v -> %v", before.NextRetry, after.NextRetry)
	}
	if after.Notice == "" {
		t.Fatal("the click was swallowed without telling the user why")
	}
}

// The failure cooldown keeps its own behaviour: still blocking, still judged by
// its deadline.
func TestManualClickHonoursFailureCooldown(t *testing.T) {
	p := &fakePortal{errs: []error{portal.ErrNoResponse}}
	k, c, _ := setup(p, "a")
	k.Tick(ctx) // fails: Failures=1, cooldown = Backoff[0]

	before := k.State()
	if before.Failures != 1 || before.NextRetry.IsZero() {
		t.Fatalf("precondition: %+v", before)
	}
	c.advance(time.Second)
	k.handle(ctx, cmdLogin, false)
	if p.logins != 1 {
		t.Fatalf("click resubmitted inside the failure cooldown: logins=%d", p.logins)
	}
	if got := k.State(); !got.NextRetry.Equal(before.NextRetry) {
		t.Fatalf("click moved the failure cooldown: %v -> %v", before.NextRetry, got.NextRetry)
	}
}

// Once the deadline has passed the ordinary path is open again.
func TestManualClickAfterCooldownProceeds(t *testing.T) {
	p := &fakePortal{results: []portal.Result{
		{OK: true, Warn: "等待生效"}, // automatic attempt, routing pending
		{OK: true},                  // the click
	}}
	k, c, _ := setup(p, "a")
	k.login(ctx, false)
	p.online = false // confirmed, but the network is not routed yet

	before := k.State()
	c.advance(before.NextRetry.Sub(c.now()))
	k.handle(ctx, cmdLogin, false)

	if p.logins != 2 {
		t.Fatalf("the click did not run after the cooldown: logins=%d", p.logins)
	}
	if s := k.State(); s.Phase != Online || s.Online != true {
		t.Fatalf("%+v", s)
	}
}
