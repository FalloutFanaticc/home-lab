// Homelab dashboard for the Steam Deck's built-in display (VT console).
//
// Read-only aggregator TUI: Proxmox VE cluster (quorum, nodes, guests,
// storage, network, tasks) + Kubernetes (servers, pods, deployments,
// events, Flux status) + local journal errors. Runs unprivileged on
// tty1 under systemd (see hosts/steamdeck/homelab-dashboard.service);
// credentials arrive via systemd credentials or token files (0600).
//
// Deliberately NOT a login shell and never a boot dependency: exiting
// the TUI just restarts it, Ctrl+Alt+F2..F6 remain normal getty logins.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// ---------- config ----------

type Config struct {
	PVEURLs     []string
	K8sURLs     []string
	PollSeconds int
	PVEToken    string
	K8sToken    string
	PVECA       string
	K8sCA       string
}

func loadConfigFile(path string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

func readToken(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func credPath(name string, fallbacks ...string) string {
	if dir := os.Getenv("CREDENTIALS_DIRECTORY"); dir != "" {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, f := range fallbacks {
		if _, err := os.Stat(f); err == nil {
			return f
		}
	}
	return ""
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// ---------- snapshot ----------

type snapshot struct {
	pve     *PVEData
	k8s     *K8sData
	journal []string
	pveAt   time.Time
	k8sAt   time.Time
	pveErr  string
	k8sErr  string
}

type fetchResult struct {
	pve     *PVEData
	k8s     *K8sData
	journal []string
	pveErr  string
	k8sErr  string
	at      time.Time
}

// ---------- model ----------

type model struct {
	cfg       Config
	pve       *pveClient
	k8s       *k8sClient
	snap      snapshot
	page      int // 0 overview, 1 nodes, 2 guests, 3 k8s, 4 errors
	scroll    int
	help      bool
	w, h      int
	started   time.Time
	fetching  bool // guard: never run concurrent fetches (tick pile-up)
	fetchFrom time.Time
}

var pageNames = []string{"Overview", "Nodes", "Guests", "Kubernetes", "Errors"}

type tickMsg time.Time
type fetchMsg fetchResult

func (m model) fetchCmd() tea.Cmd {
	pveC, k8sC := m.pve, m.k8s
	return func() tea.Msg {
		res := fetchResult{at: time.Now()}
		if pveC != nil {
			d, err := pveC.Fetch()
			if err != nil {
				res.pveErr = err.Error()
			} else {
				res.pve = d
			}
		}
		if k8sC != nil {
			d, err := k8sC.Fetch()
			if err != nil {
				res.k8sErr = err.Error()
			} else {
				res.k8s = d
			}
		}
		res.journal = journalErrors(6)
		return res
	}
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.fetchCmd(), tickCmd())
}

// startFetch marks a fetch in-flight and returns its Cmd. The caller
// must use the returned model (bubbletea Update is value-receiver).
func (m model) startFetch() (model, tea.Cmd) {
	if m.fetching {
		return m, nil
	}
	m.fetching = true
	m.fetchFrom = time.Now()
	return m, m.fetchCmd()
}

func (m *model) applyFetch(r fetchResult) {
	if r.pve != nil {
		m.snap.pve = r.pve
		m.snap.pveAt = r.at
		m.snap.pveErr = ""
	} else if r.pveErr != "" {
		m.snap.pveErr = r.pveErr
	}
	if r.k8s != nil {
		m.snap.k8s = r.k8s
		m.snap.k8sAt = r.at
		m.snap.k8sErr = ""
	} else if r.k8sErr != "" {
		m.snap.k8sErr = r.k8sErr
	}
	if r.journal != nil {
		m.snap.journal = r.journal
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		// poll cadence: refetch when due and no fetch already running.
		// (Without the guard, a slow fetch triggers a new fetch every
		// tick — pile-up observed 2026-12-13: 100% CPU, 1.4G RSS.)
		poll := time.Duration(m.cfg.PollSeconds) * time.Second
		due := (!m.snap.pveAt.IsZero() && time.Since(m.snap.pveAt) >= poll) ||
			(m.snap.pveAt.IsZero() && time.Since(m.started) > poll)
		if due && !m.fetching {
			m2, cmd := m.startFetch()
			return m2, tea.Batch(cmd, tickCmd())
		}
		return m, tickCmd()
	case fetchResult:
		m.fetching = false
		m.applyFetch(msg)
		return m, tickCmd()
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "tab", "right":
			m.page = (m.page + 1) % len(pageNames)
			m.scroll = 0
		case "shift+tab", "left":
			m.page = (m.page + len(pageNames) - 1) % len(pageNames)
			m.scroll = 0
		case "1", "2", "3", "4", "5":
			m.page = int(msg.String()[0] - '1')
			m.scroll = 0
		case "r":
			m2, cmd := m.startFetch()
			return m2, cmd
		case "?":
			m.help = !m.help
		case "up", "k":
			if m.scroll > 0 {
				m.scroll--
			}
		case "down", "j":
			m.scroll++
		case "pgup":
			m.scroll -= 10
			if m.scroll < 0 {
				m.scroll = 0
			}
		case "pgdn":
			m.scroll += 10
		case "home":
			m.scroll = 0
		}
	}
	return m, nil
}

func (m model) View() string {
	if m.w == 0 {
		m.w, m.h = 160, 50
	}
	// Render one line short of the terminal height: writing a full
	// h-line frame scrolls the VT by one line (header lost).
	return renderFrame(m.snap, m.page, m.scroll, m.help, m.w, m.h-1, time.Now())
}

// ---------- rendering ----------

const (
	cReset = "\033[0m"
	cBold  = "\033[1m"
	cDim   = "\033[2m"
	cRed   = "\033[31m"
	cGreen = "\033[32m"
	cYel   = "\033[33m"
	cCyan  = "\033[36m"
	cWhite = "\033[37m"
)

// Charset: the Linux VT console font may lack box-drawing/block glyphs,
// so on TERM=linux we fall back to a pure-ASCII set. Detected in main.
var (
	chDash  = "─"
	chOK    = "✓"
	chFail  = "✗"
	chPart  = "◐"
	chDown  = "▼"
	chUp    = "▲"
	chSpark = []rune("▁▂▃▄▅▆▇█")
)

func setASCIICharset() {
	chDash = "-"
	chOK = "OK"
	chFail = "X"
	chPart = "~"
	chDown = "v"
	chUp = "^"
	chSpark = []rune(" .:-=+*#%@")
}

func pad(s string, w int) string {
	// pad/truncate by rune count ignoring ANSI is approximate; our
	// callers mostly pad plain segments before coloring whole lines.
	if len(s) >= w {
		return s
	}
	return s + strings.Repeat(" ", w-len(s))
}

func trunc(s string, w int) string {
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w <= 1 {
		return "…"
	}
	return string(r[:w-1]) + "…"
}

func fit(s string, w int) string {
	s = trunc(s, w)
	return pad(s, w)
}

func bar(frac float64, cells int) string {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	filled := int(frac*float64(cells) + 0.5)
	return "[" + strings.Repeat("#", filled) + strings.Repeat("-", cells-filled) + "]"
}

func spark(vals []float64, cells int) string {
	if len(vals) == 0 {
		return strings.Repeat(" ", cells)
	}
	tail := vals
	if len(tail) > cells {
		tail = tail[len(tail)-cells:]
	}
	mx := 0.0
	for _, v := range tail {
		if v > mx {
			mx = v
		}
	}
	blocks := chSpark
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", cells-len(tail)))
	for _, v := range tail {
		idx := 0
		if mx > 0 {
			idx = int(v / mx * float64(len(blocks)-1))
		}
		b.WriteRune(blocks[idx])
	}
	return b.String()
}

func fmtBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(n)/float64(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(n)/float64(1<<20))
	case n >= 1<<12:
		return fmt.Sprintf("%.1fK", float64(n)/float64(1<<12))
	default:
		return fmt.Sprintf("%d", n)
	}
}

func fmtRate(bps float64) string {
	switch {
	case bps >= 1e9:
		return fmt.Sprintf("%.1fG/s", bps/1e9)
	case bps >= 1e6:
		return fmt.Sprintf("%.1fM/s", bps/1e6)
	case bps >= 1e3:
		return fmt.Sprintf("%.0fK/s", bps/1e3)
	default:
		return fmt.Sprintf("%.0fB/s", bps)
	}
}

func fmtUptime(sec int64) string {
	d := sec / 86400
	h := (sec % 86400) / 3600
	if d > 0 {
		return fmt.Sprintf("%dd%dh", d, h)
	}
	m := (sec % 3600) / 60
	if h > 0 {
		return fmt.Sprintf("%dh%dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

func ageStr(t time.Time, ok bool) string {
	if !ok || t.IsZero() {
		return "never"
	}
	s := int(time.Since(t).Seconds())
	if s < 60 {
		return fmt.Sprintf("%ds ago", s)
	}
	return fmt.Sprintf("%dm ago", s/60)
}

func srcStatus(name string, at time.Time, errStr string) string {
	if errStr != "" {
		return fmt.Sprintf("%s%s STALE %s (%s)%s", cRed, name, at.Format("15:04:05"), ageStr(at, !at.IsZero()), cReset)
	}
	if at.IsZero() {
		return fmt.Sprintf("%s%s …%s", cDim, name, cReset)
	}
	return fmt.Sprintf("%s%s %s %s%s", cGreen, name, at.Format("15:04:05"), chOK, cReset)
}

func fluxSummary(k *K8sData) string {
	if k == nil {
		return "n/a"
	}
	parts := []string{}
	for _, f := range k.FluxKustom {
		if f.Ready == "True" {
			parts = append(parts, f.Name+" "+chOK)
		} else {
			parts = append(parts, f.Name+" "+chFail)
		}
	}
	if len(parts) == 0 {
		return "no kustomizations"
	}
	return strings.Join(parts, "  ")
}

func renderFrame(s snapT, page, scroll int, help bool, w, h int, now time.Time) string {
	if w < 40 {
		w = 40
	}
	if h < 12 {
		h = 12
	}
	var lines []string
	// header
	left := " HOMELAB DASHBOARD | steamdeck"
	lines = append(lines, cBold+fit(left, w-8)+now.Format("15:04:05")+cReset)
	lines = append(lines, srcStatus("PVE", s.pveAt, firstNonEmpty(s.pveErr, staleErr(s.pveAt)))+"   "+
		srcStatus("K8s", s.k8sAt, firstNonEmpty(s.k8sErr, staleErr(s.k8sAt)))+
		"   etcd: "+cYel+"UNVERIFIED"+cReset+" (servers Ready proxy only)")
	// page tabs
	tabs := ""
	for i, n := range pageNames {
		if i == page {
			tabs += cBold + cCyan + "[" + n + "]" + cReset + " "
		} else {
			tabs += cDim + n + cReset + " "
		}
	}
	lines = append(lines, " "+tabs)
	lines = append(lines, strings.Repeat(chDash, w))

	var body []string
	switch page {
	case 1:
		body = pageNodes(s, w)
	case 2:
		body = pageGuests(s, w)
	case 3:
		body = pageK8s(s, w)
	case 4:
		body = pageErrors(s, w)
	default:
		body = pageOverview(s, w, now)
	}
	// apply scroll
	if scroll > 0 {
		if scroll >= len(body) {
			scroll = len(body) - 1
		}
		if scroll < 0 {
			scroll = 0
		}
		body = body[scroll:]
	}
	avail := h - len(lines) - 2
	if avail < 1 {
		avail = 1
	}
	if len(body) > avail {
		body = body[:avail]
	}
	lines = append(lines, body...)
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	if help {
		lines = append(lines, cCyan+"Tab/arrows page | up/down scroll | r refresh | q quit (service restarts) | Ctrl+Alt+F2 shell"+cReset)
	} else {
		lines = append(lines, cDim+"Tab page | r refresh | F2..F6 shell login | etcd shown UNVERIFIED unless directly checked"+cReset)
	}
	return strings.Join(lines, "\n")
}

type snapT = snapshot

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func staleErr(at time.Time) string {
	if !at.IsZero() && time.Since(at) > 60*time.Second {
		return "stale"
	}
	return ""
}

func section(title string, w int) string {
	return cBold + chDash + chDash + " " + title + " " + strings.Repeat(chDash, max(0, w-len(title)-5)) + cReset
}

func pageOverview(s snapshot, w int, now time.Time) []string {
	var out []string
	pve, k8s := s.pve, s.k8s
	// status strip
	quorum := "PVE quorum: n/a"
	if pve != nil {
		q := cRed + "NOT QUORATE" + cReset
		if pve.Quorate {
			q = cGreen + "QUORATE " + chOK + cReset
		}
		quorum = fmt.Sprintf("PVE quorum: %s (%d nodes)", q, pve.NodeCount)
	}
	k8sReady, k8sEtcd := 0, 0
	if k8s != nil {
		for _, n := range k8s.Nodes {
			if n.Ready {
				k8sReady++
			}
			if n.Etcd {
				k8sEtcd++
			}
		}
	}
	out = append(out, fmt.Sprintf(" %-28s %-44s Flux: %s", quorum,
		fmt.Sprintf("K8s servers: %d/%d Ready | etcd members(label): %d | "+cYel+"UNVERIFIED"+cReset, k8sReady, lenOf(k8s), k8sEtcd),
		fluxSummary(k8s)))
	out = append(out, section("NODES (Proxmox)", w))
	if pve == nil {
		out = append(out, "  "+cRed+"no data"+cReset)
	} else {
		for _, n := range pve.Nodes {
			memFrac := frac(n.Mem, n.MaxMem)
			diskFrac := frac(n.Disk, n.MaxDisk)
			st := n.Status
			if st != "online" {
				st = cRed + st + cReset
			}
			rrd := pve.RRD[n.Name]
			netSpark := spark(rrd.NetIn, 12)
			rateIn, rateOut := lastAvg(rrd.NetIn), lastAvg(rrd.NetOut)
			out = append(out, fmt.Sprintf(" %-10s %-7s cpu %3.0f%% %s mem %3.0f%% %s disk %3.0f%% up %-6s net%s%-8s%s%-8s %s",
				n.Name, st, n.CPU*100, bar(n.CPU, 8), memFrac*100, bar(memFrac, 8), diskFrac*100, fmtUptime(n.Uptime), chDown, fmtRate(rateIn), chUp, fmtRate(rateOut), netSpark))
		}
	}
	out = append(out, section("GUESTS", w))
	if pve != nil {
		vmRun, vmTot, ctRun, ctTot := 0, 0, 0, 0
		var stopped []string
		for _, g := range pve.Guests {
			stoppedFlag := g.Status != "running"
			if g.Type == "qemu" {
				vmTot++
				if !stoppedFlag {
					vmRun++
				}
			} else {
				ctTot++
				if !stoppedFlag {
					ctRun++
				}
			}
			if stoppedFlag {
				label := g.ID
				if g.Name != "" {
					label += " " + g.Name
				}
				stopped = append(stopped, label)
			}
		}
		out = append(out, fmt.Sprintf("  VM %d/%d running | CT %d/%d running", vmRun, vmTot, ctRun, ctTot))
		if len(stopped) > 0 {
			out = append(out, "  "+cDim+"stopped:"+cReset+" "+trunc(strings.Join(stopped, ", "), w-12))
		}
	}
	out = append(out, section("KUBERNETES", w))
	if k8s == nil {
		out = append(out, "  "+cRed+"no data"+cReset)
	} else {
		out = append(out, fmt.Sprintf("  pods %d total | %d bad | deployments %d (%d not ready)", k8s.PodTotal, len(k8s.BadPods), k8s.DeployTotal, len(k8s.DeployStale)))
		for _, b := range k8s.BadPods[:min(3, len(k8s.BadPods))] {
			out = append(out, "   "+cRed+chFail+" "+b.Namespace+"/"+b.Name+" "+b.Phase+" "+b.Reason+" ("+strconv.Itoa(int(b.Restarts))+" restarts)"+cReset)
		}
		for _, d := range k8s.DeployStale[:min(3, len(k8s.DeployStale))] {
			out = append(out, "   "+cYel+chPart+" "+d.Namespace+"/"+d.Name+" "+strconv.Itoa(int(d.Ready))+"/"+strconv.Itoa(int(d.Desired))+" ready"+cReset)
		}
		for _, e := range k8s.WarningEvents[:min(3, len(k8s.WarningEvents))] {
			out = append(out, "   "+cDim+fmt.Sprintf("[%s] %s %s: %s", e.Namespace, e.Reason, e.Object, trunc(e.Message, 60))+cReset)
		}
	}
	out = append(out, section("RECENT ERRORS", w))
	errLines := errorLines(s, 5)
	if len(errLines) == 0 {
		out = append(out, "  "+cGreen+"none"+cReset)
	}
	out = append(out, errLines...)
	return out
}

func lenOf(k *K8sData) int {
	if k == nil {
		return 0
	}
	return len(k.Nodes)
}

func frac(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(part) / float64(total)
}

func lastAvg(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	tail := v
	if len(tail) > 5 {
		tail = tail[len(tail)-5:]
	}
	s := 0.0
	for _, x := range tail {
		s += x
	}
	return s / float64(len(tail))
}

func errorLines(s snapshot, n int) []string {
	var out []string
	if s.pve != nil {
		for _, t := range s.pve.BadTasks[:min(3, len(s.pve.BadTasks))] {
			out = append(out, "  "+cRed+fmt.Sprintf("[pve %s] %s %s (%s)", t.Node, t.Type, t.Status, ageStr(time.Unix(t.Start, 0), true))+cReset)
		}
	}
	if s.k8s != nil {
		for _, e := range s.k8s.WarningEvents[:min(3, len(s.k8s.WarningEvents))] {
			out = append(out, "  "+cYel+fmt.Sprintf("[k8s %s] %s %s: %s", e.Namespace, e.Reason, e.Object, trunc(e.Message, 70))+cReset)
		}
	}
	for _, j := range s.journal[:min(2, len(s.journal))] {
		out = append(out, "  "+cDim+"[journal] "+trunc(j, 100)+cReset)
	}
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func pageNodes(s snapshot, w int) []string {
	var out []string
	out = append(out, section("PROXMOX NODES — detail", w))
	if s.pve == nil {
		return append(out, "  "+cRed+"no data"+cReset)
	}
	for _, n := range s.pve.Nodes {
		rrd := s.pve.RRD[n.Name]
		out = append(out, fmt.Sprintf(" %s (%s) cpu %.0f%% mem %s/%s disk %s/%s up %s",
			cBold+n.Name+cReset, n.Status, n.CPU*100, fmtBytes(n.Mem), fmtBytes(n.MaxMem), fmtBytes(n.Disk), fmtBytes(n.MaxDisk), fmtUptime(n.Uptime)))
		out = append(out, "   cpu/ram spark(60m):  "+spark(rrd.CPU, 30)+"  net-in: "+spark(rrd.NetIn, 30))
		out = append(out, "   net-out spark:       "+spark(rrd.NetOut, 30))
		for _, st := range s.pve.Storages {
			if st.Node == n.Name {
				out = append(out, fmt.Sprintf("   storage %-14s %-7s %s %.0f%% of %s", st.Name, st.Type, bar(st.UsedFraction, 10), st.UsedFraction*100, fmtBytes(st.Total)))
			}
		}
		out = append(out, "")
	}
	return out
}

func pageGuests(s snapshot, w int) []string {
	var out []string
	out = append(out, section("GUESTS — all", w))
	if s.pve == nil {
		return append(out, "  "+cRed+"no data"+cReset)
	}
	guests := append([]PVEResource{}, s.pve.Guests...)
	sort.Slice(guests, func(i, j int) bool {
		if guests[i].Node != guests[j].Node {
			return guests[i].Node < guests[j].Node
		}
		return guests[i].ID < guests[j].ID
	})
	for _, g := range guests {
		st := g.Status
		if st != "running" {
			st = cDim + st + cReset
		}
		nm := g.Name
		if nm == "" {
			nm = "?"
		}
		out = append(out, fmt.Sprintf("  %-12s %-20s %-8s %s", g.ID, trunc(nm, 20), g.Node, st))
	}
	return out
}

func pageK8s(s snapshot, w int) []string {
	var out []string
	out = append(out, section("KUBERNETES — detail", w))
	if s.k8s == nil {
		return append(out, "  "+cRed+"no data"+cReset)
	}
	k := s.k8s
	out = append(out, cBold+" Nodes"+cReset)
	for _, n := range k.Nodes {
		st := cRed + "NotReady" + cReset
		if n.Ready {
			st = cGreen + "Ready" + cReset
		}
		et := ""
		if n.Etcd {
			et = " etcd"
		}
		out = append(out, fmt.Sprintf("  %-10s %s%s", n.Name, st, et))
	}
	out = append(out, cBold+" Bad pods ("+strconv.Itoa(len(k.BadPods))+")"+cReset)
	if len(k.BadPods) == 0 {
		out = append(out, "  "+cGreen+"none"+cReset)
	}
	for _, b := range k.BadPods {
		out = append(out, fmt.Sprintf("  %s/%s %s %s restarts=%d", b.Namespace, b.Name, b.Phase, b.Reason, b.Restarts))
	}
	out = append(out, cBold+" Deployments not ready ("+strconv.Itoa(len(k.DeployStale))+")"+cReset)
	for _, d := range k.DeployStale {
		out = append(out, fmt.Sprintf("  %s/%s %d/%d", d.Namespace, d.Name, d.Ready, d.Desired))
	}
	out = append(out, cBold+" Flux Kustomizations"+cReset)
	for _, f := range k.FluxKustom {
		out = append(out, fmt.Sprintf("  %-14s %-8s %s", f.Name, fluxMark(f.Ready), f.Revision))
	}
	out = append(out, cBold+" Flux HelmReleases ("+strconv.Itoa(len(k.FluxHelm))+")"+cReset)
	for _, f := range k.FluxHelm {
		out = append(out, fmt.Sprintf("  %s/%-24s %s", f.Namespace, f.Name, fluxMark(f.Ready)))
	}
	out = append(out, cBold+" Recent Warning events"+cReset)
	for _, e := range k.WarningEvents[:min(12, len(k.WarningEvents))] {
		out = append(out, fmt.Sprintf("  %s %s/%s %s: %s", e.Last.Format("15:04"), e.Namespace, e.Object, e.Reason, trunc(e.Message, 80)))
	}
	return out
}

func fluxMark(ready string) string {
	if ready == "True" {
		return cGreen + "True" + chOK + cReset
	}
	return cRed + ready + chFail + cReset
}

func pageErrors(s snapshot, w int) []string {
	var out []string
	out = append(out, section("RECENT ERRORS — detail", w))
	out = append(out, cBold+" Proxmox tasks (non-OK)"+cReset)
	if s.pve == nil || len(s.pve.BadTasks) == 0 {
		out = append(out, "  "+cGreen+"none"+cReset)
	} else {
		for _, t := range s.pve.BadTasks {
			out = append(out, fmt.Sprintf("  [%s] %s %s user=%s %s", t.Node, t.Type, t.Status, t.User, time.Unix(t.Start, 0).Format("15:04:05")))
		}
	}
	out = append(out, cBold+" Kubernetes Warning events"+cReset)
	if s.k8s == nil || len(s.k8s.WarningEvents) == 0 {
		out = append(out, "  "+cGreen+"none"+cReset)
	} else {
		for _, e := range s.k8s.WarningEvents[:min(15, len(s.k8s.WarningEvents))] {
			out = append(out, fmt.Sprintf("  %s %s %s/%s: %s", e.Last.Format("15:04:05"), e.Namespace, e.Reason, e.Object, trunc(e.Message, 90)))
		}
	}
	out = append(out, cBold+" Local journal (err+)"+cReset)
	if len(s.journal) == 0 {
		out = append(out, "  "+cGreen+"none readable"+cReset)
	}
	for _, j := range s.journal {
		out = append(out, "  "+trunc(j, w-3))
	}
	return out
}

// ---------- main ----------

func main() {
	var (
		configPath  = flag.String("config", "/etc/homelab-dashboard/dashboard.conf", "config file (key=value)")
		pveTokenF   = flag.String("pve-token-file", "", "file with PVEAPIToken value (user@realm!id=secret)")
		k8sTokenF   = flag.String("k8s-token-file", "", "file with Kubernetes SA bearer token")
		pveCA       = flag.String("pve-ca", "", "PVE cluster CA PEM file")
		k8sCA       = flag.String("k8s-ca", "", "Kubernetes CA PEM file")
		once        = flag.Bool("once", false, "fetch once, print one frame, exit")
		onceW       = flag.Int("width", 160, "frame width for --once")
		onceH       = flag.Int("height", 50, "frame height for --once")
	)
	flag.Parse()

	if os.Getenv("TERM") == "linux" {
		setASCIICharset()
	}
	fileCfg := loadConfigFile(*configPath)
	cfg := Config{
		PVEURLs:     splitList(firstNonEmpty(fileCfg["pve_urls"], "https://192.168.0.28:8006,https://192.168.0.35:8006,https://192.168.0.74:8006")),
		K8sURLs:     splitList(firstNonEmpty(fileCfg["k8s_urls"], "https://192.168.0.66:6443,https://192.168.0.67:6443,https://192.168.0.68:6443")),
		PollSeconds: 5,
	}
	if v := fileCfg["poll_seconds"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.PollSeconds = n
		}
	}
	if *pveTokenF == "" {
		*pveTokenF = credPath("pve_token", "/etc/homelab-dashboard/pve-token")
	}
	if *k8sTokenF == "" {
		*k8sTokenF = credPath("k8s_token", "/etc/homelab-dashboard/k8s-token")
	}
	if *pveCA == "" {
		*pveCA = credPath("cluster_ca", "/etc/homelab-dashboard/cluster-ca.pem")
	}
	if *k8sCA == "" {
		*k8sCA = credPath("k8s_ca", "/etc/homelab-dashboard/k8s-ca.pem")
	}
	cfg.PVEToken = readToken(*pveTokenF)
	cfg.K8sToken = readToken(*k8sTokenF)
	cfg.PVECA = *pveCA
	cfg.K8sCA = *k8sCA

	var pveC *pveClient
	if c, err := newPVEClient(cfg.PVEURLs, cfg.PVEToken, cfg.PVECA); err == nil {
		pveC = c
	} else {
		fmt.Fprintf(os.Stderr, "pve client: %v\n", err)
	}
	var k8sC *k8sClient
	if c, err := newK8sClient(cfg.K8sURLs, cfg.K8sToken, cfg.K8sCA); err == nil {
		k8sC = c
	} else {
		fmt.Fprintf(os.Stderr, "k8s client: %v\n", err)
	}

	m := model{cfg: cfg, pve: pveC, k8s: k8sC, started: time.Now()}
	if *once {
		res := fetchSync(pveC, k8sC)
		m.applyFetch(res)
		fmt.Println(renderFrame(m.snap, 0, 0, false, *onceW, *onceH, time.Now()))
		return
	}
	prog := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "dashboard: %v\n", err)
		os.Exit(1)
	}
}

func fetchSync(pveC *pveClient, k8sC *k8sClient) fetchResult {
	res := fetchResult{at: time.Now()}
	if pveC != nil {
		if d, err := pveC.Fetch(); err != nil {
			res.pveErr = err.Error()
		} else {
			res.pve = d
		}
	}
	if k8sC != nil {
		if d, err := k8sC.Fetch(); err != nil {
			res.k8sErr = err.Error()
		} else {
			res.k8s = d
		}
	}
	res.journal = journalErrors(6)
	return res
}
