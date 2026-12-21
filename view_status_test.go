package main

import (
	"strings"
	"testing"

	"github.com/xiaomai1011/GZIST-NetKeeper/internal/art"
	"github.com/xiaomai1011/GZIST-NetKeeper/internal/keeper"
	"github.com/xiaomai1011/GZIST-NetKeeper/internal/portal"
)

// The two fields are independent: a working connection does not rewrite the
// result of the last authentication attempt, and an unresolved attempt does not
// make the connection look broken.
func TestDescribeSeparatesNetworkAndAuth(t *testing.T) {
	cases := []struct {
		name  string
		st    keeper.State
		title string
	}{
		{"unknown network", keeper.State{Phase: keeper.Offline, KeepAlive: true, Reason: portal.ReasonPortalFailed}, "网络异常"},
		{"confirmed unauthenticated", keeper.State{Phase: keeper.Offline, KeepAlive: true, Reason: portal.ReasonPortalHijack}, "未认证"},
		{"online", keeper.State{Phase: keeper.Online, Online: true}, "在线"},
		{"online, attempt unconfirmed", keeper.State{
			Phase: keeper.Online, Online: true, Auth: "未确认（网络已恢复）",
		}, "在线"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := describe(tc.st, true); got.title != tc.title {
				t.Fatalf("title %q want %q", got.title, tc.title)
			}
		})
	}

	// A failed attempt stays visible while the network is up.
	st := keeper.State{Phase: keeper.Online, Online: true, Auth: "失败：AC999"}
	if got := describe(st, true); got.title != "在线" {
		t.Fatalf("auth text changed the network title: %q", got.title)
	}
	if st.Auth == "" {
		t.Fatal("auth result was lost")
	}
}

func TestNetUnknownOnlyForGenuineUnknown(t *testing.T) {
	m := &model{st: keeper.State{Phase: keeper.Offline, KeepAlive: true, Reason: portal.ReasonPortalFailed}}
	if !m.netUnknown() {
		t.Fatal("unknown state not detected")
	}
	m.st = keeper.State{Phase: keeper.Offline, Reason: portal.ReasonPortalHijack}
	if m.netUnknown() {
		t.Fatal("unauthenticated state asked for confirmation")
	}
	m.st = keeper.State{Phase: keeper.Online, Online: true, Reason: portal.ReasonPortalFailed}
	if m.netUnknown() {
		t.Fatal("online state asked for confirmation")
	}
	m.st = keeper.State{Phase: keeper.LoggingIn, Reason: portal.ReasonPortalFailed}
	if m.netUnknown() {
		t.Fatal("busy state asked for confirmation")
	}
}

func TestNetLabel(t *testing.T) {
	cases := []struct {
		name string
		st   keeper.State
		want string
	}{
		{"online", keeper.State{Phase: keeper.Online, Online: true}, "在线"},
		{"unauthenticated", keeper.State{Reason: portal.ReasonPortalHijack}, "未认证"},
		{"unknown keeps the reason", keeper.State{Reason: portal.ReasonParamConflict}, "未知（param_conflict）"},
		{"nothing known yet", keeper.State{}, "—"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := netLabel(tc.st)
			if got != tc.want {
				t.Fatalf("%q want %q", got, tc.want)
			}
			if tc.name == "unknown keeps the reason" && !strings.Contains(got, "param_conflict") {
				t.Fatalf("reason not shown: %q", got)
			}
		})
	}
}

// A working connection and "automatic keepalive is paused because the user
// logged out" are two independent facts. The pause must not hide the network
// and the network must not hide the pause.
func TestDescribeSeparatesNetworkAndLogoutPause(t *testing.T) {
	online := keeper.State{Phase: keeper.Online, Online: true,
		Pause: keeper.PausedByLogout, KeepAlive: true, Auth: "已注销（用户主动注销）"}
	got := describe(online, true)
	if !strings.Contains(got.title, "在线") || !strings.Contains(got.title, "注销") {
		t.Fatalf("both facts belong in the title: %q", got.title)
	}
	if !strings.Contains(got.line, "暂停") {
		t.Fatalf("the pause is not explained: %q", got.line)
	}
	if got.tray != art.TrayOffline {
		t.Fatalf("the tray icon claims everything is fine: %v", got.tray)
	}
	if netLabel(online) != "在线" {
		t.Fatalf("the network field lost the reachability: %q", netLabel(online))
	}

	// Logged out and the probe could not tell: say so.
	unknown := keeper.State{Phase: keeper.Offline, Pause: keeper.PausedByLogout, Reason: portal.ReasonPortalFailed}
	if g := describe(unknown, true); !strings.Contains(g.title, "未知") || !strings.Contains(g.title, "注销") {
		t.Fatalf("%q", g.title)
	}

	// A confirmed-unauthenticated network is not an unknown one.
	hijack := keeper.State{Phase: keeper.Offline, Pause: keeper.PausedByLogout, Reason: portal.ReasonPortalHijack}
	if g := describe(hijack, true); g.title != "已注销" {
		t.Fatalf("%q", g.title)
	}
	if g := describe(keeper.State{Phase: keeper.Offline, Pause: keeper.PausedByLogout}, true); g.title != "已注销" {
		t.Fatalf("%q", g.title)
	}
}

// A failed logout pauses keepalive exactly like a successful one, so the pause
// alone can never be read as 已注销. Whatever the probe can say about the
// network, the title reports the failure, the network keeps its own field and
// the tray never looks healthy.
func TestDescribeReportsFailedLogoutInEveryNetworkState(t *testing.T) {
	const failure = "注销失败: 门户无响应"
	cases := []struct {
		name  string
		st    keeper.State
		title string
		net   string
	}{
		{
			"reachable",
			keeper.State{Phase: keeper.Offline, Online: true, Pause: keeper.PausedByLogout, LastError: failure},
			"注销失败 · 网络在线", "在线",
		},
		{
			"unauthenticated",
			keeper.State{Phase: keeper.Offline, Reason: portal.ReasonPortalHijack, Pause: keeper.PausedByLogout, LastError: failure},
			"注销失败 · 网络未认证", "未认证",
		},
		{
			"unknown",
			keeper.State{Phase: keeper.Offline, Reason: portal.ReasonPortalFailed, Pause: keeper.PausedByLogout, LastError: failure},
			"注销失败 · 网络状态未知", "未知（" + portal.ReasonPortalFailed + "）",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := describe(tc.st, true)
			if got.title != tc.title {
				t.Fatalf("title = %q, want %q", got.title, tc.title)
			}
			if strings.Contains(got.title, "已注销") {
				t.Fatalf("a failed logout is reported as a success: %q", got.title)
			}
			if got.tray == art.TrayOnline {
				t.Fatalf("the tray claims a healthy connection after a failed logout")
			}
			if got.tray != art.TrayError {
				t.Fatalf("tray = %v, want error", got.tray)
			}
			if label := netLabel(tc.st); label != tc.net {
				t.Fatalf("the network field = %q, want %q", label, tc.net)
			}
		})
	}
}

// A successful logout supersedes the previous login: the state it leaves behind
// carries no error code and no error text, so neither the advice line nor the
// banner in statusCard has anything stale left to render.
func TestDescribeDoesNotRepeatAStaleLoginAdvice(t *testing.T) {
	// What statusCard renders comes straight from these two fields.
	stale := keeper.State{Phase: keeper.Offline, Pause: keeper.PausedByServer,
		RetCode: 8, LastError: portal.Advice(8), KeepAlive: true}
	if stale.RetCode == 0 || stale.LastError != portal.Advice(8) {
		t.Fatalf("precondition: the stale advice is not what the card would show: %+v", stale)
	}

	// What keeper.logout leaves behind on success.
	after := keeper.State{Phase: keeper.Offline, Pause: keeper.PausedByLogout,
		KeepAlive: true, Auth: "已注销（用户主动注销）"}
	g := describe(after, true)
	if g.title != "已注销" {
		t.Fatalf("a successful logout is not reported: %q", g.title)
	}
	if after.RetCode != 0 || after.LastError != "" {
		t.Fatalf("the card still has the previous login to render: %+v", after)
	}
	if strings.Contains(g.line, portal.Advice(8)) || strings.Contains(g.line, "ret_code") {
		t.Fatalf("the card still talks about the previous login: %q", g.line)
	}
}

// A hint may only name a button that is on screen for that state: the row shows
// 「强制登录」 while the network state is unknown and 「立即登录」 otherwise. And a
// reachable network must not be told to authenticate again — the click there only
// resumes keepalive.
func TestAdviceNamesTheButtonThatIsActuallyShown(t *testing.T) {
	const (
		immediate = "「立即登录」"
		forced    = "「强制登录」"
	)
	cases := []struct {
		name string
		st   keeper.State
		want string
	}{
		{"logout failed, network online", keeper.State{Phase: keeper.Offline, Online: true, Pause: keeper.PausedByLogout, LastError: "注销失败: 门户无响应"}, immediate},
		{"logout failed, network unauthenticated", keeper.State{Phase: keeper.Offline, Reason: portal.ReasonPortalHijack, Pause: keeper.PausedByLogout, LastError: "注销失败: 门户无响应"}, immediate},
		{"logout failed, network unknown", keeper.State{Phase: keeper.Offline, Reason: portal.ReasonPortalFailed, Pause: keeper.PausedByLogout, LastError: "注销失败: 门户无响应"}, forced},
		{"logged out, network online", keeper.State{Phase: keeper.Offline, Online: true, Pause: keeper.PausedByLogout, KeepAlive: true}, immediate},
		{"logged out, network unknown", keeper.State{Phase: keeper.Offline, Reason: portal.ReasonPortalFailed, Pause: keeper.PausedByLogout}, forced},
	}
	for _, c := range cases {
		got := describe(c.st, true)
		if !strings.Contains(got.line, c.want) {
			t.Fatalf("%s: hint %q must name the button that is on screen %s", c.name, got.line, c.want)
		}
		other := immediate
		if c.want == immediate {
			other = forced
		}
		if strings.Contains(got.line, other) {
			t.Fatalf("%s: hint %q names a button that is not on screen (%s)", c.name, got.line, other)
		}
	}

	// A reachable network is not a reason to authenticate again.
	for _, st := range []keeper.State{
		{Phase: keeper.Offline, Online: true, Pause: keeper.PausedByLogout, LastError: "注销失败: 门户无响应"},
		{Phase: keeper.Offline, Online: true, Pause: keeper.PausedByLogout},
	} {
		if got := describe(st, true); strings.Contains(got.line, "重新认证") {
			t.Fatalf("an online network was told to authenticate again: %q", got.line)
		}
	}

	// The label helper agrees with the login row itself.
	if loginButton(keeper.State{Phase: keeper.Offline, Online: true}) != "立即登录" {
		t.Fatalf("a reachable network must show 立即登录")
	}
	if loginButton(keeper.State{Phase: keeper.Offline, Reason: portal.ReasonPortalFailed}) != "强制登录" {
		t.Fatalf("an unknown network must show 强制登录")
	}
}
