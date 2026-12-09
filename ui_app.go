package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/agentproto"
	"github.com/wuhen8/fletra/internal/hostimport"
	"github.com/wuhen8/fletra/internal/hostproto"
)

const (
	screenOverview = "overview"
	screenHost     = "host"
	screenTerms    = "terms"
	screenBatch    = "batch"
	screenFlow     = "flow"
	screenTask     = "task"
	screenLocal    = "local"
	screenSettings = "settings"
)

// The chrome stays compact so the terminal keeps the workspace. These widths
// are shared by layout, the window resize floor and the side panel drawer.
const (
	leftRailWidth      float32 = 44
	leftSidebarWidth   float32 = 248
	rightRailWidth     float32 = 36
	defaultRightPanelW float32 = 340
	minRightPanelWidth float32 = 260
	maxRightPanelWidth float32 = 520
	terminalMinWidth   float32 = 280
)

// The bottom terminal dock is a row of feature icons; each selects the panel
// that opens beneath it. Command input and saved command blocks are separate
// panels so each can be opened without the other.
const (
	bottomPanelCommands = "commands"
	bottomPanelBlocks   = "blocks"
)

// hostForm holds the host editor's values. Password fields start empty on
// purpose; the vault never reveals a stored secret to the interface.
type hostForm struct {
	ID                string
	Name              string
	Group             string
	Protocol          string
	AgentID           string
	Address           string
	Port              string
	SerialPort        string
	SerialBaud        string
	SerialDataBits    string
	SerialStopBits    string
	SerialParity      string
	SerialFlow        string
	Username          string
	CredentialID      string
	AuthMode          string
	KeyPath           string
	CertificatePath   string
	ProxyJump         string
	FTPS              bool
	KeepAliveInterval string
	KeepAliveCountMax string
	LoginBlockID      string
	Password          string
	Passphrase        string
	RootPassword      string
	ClearPassword     bool
	ClearPassphrase   bool
	ClearRootPassword bool
	ShowPassword      bool
	ShowRootPassword  bool
	Err               string
}

type credentialForm struct {
	ID              string
	Name            string
	Username        string
	AuthMode        string
	KeyPath         string
	CertificatePath string
	Password        string
	Passphrase      string
	ClearPassword   bool
	ClearPassphrase bool
	ShowPassword    bool
	HasPassword     bool
	HasPassphrase   bool
	Err             string
}

type promptState struct {
	Open   bool
	Title  string
	Label  string
	Value  string
	Action func(string)
}

type confirmState struct {
	Open          bool
	Danger        bool
	Title         string
	Message       string
	ConfirmLabel  string
	CheckboxLabel string
	Checkbox      bool
	CheckboxFunc  func(bool)
	Action        func()
}

// quitPromptState is the in-app confirmation shown before quitting or closing
// the window while connections, tasks or transfers are still active.
type quitPromptState struct {
	Open    bool
	Title   string
	Message string
	Detail  string
	Then    func()
}

type batchHostState struct {
	ID             string
	Status         string
	Auth           string
	LatencyMs      int64
	ServerVersion  string
	Err            string
	HostKeyChanged bool
	Output         string
	StdErr         string
	ExitCode       int
	Logged         bool
	File           string
	Index          int
	Total          int
	Sent           int64
	Size           int64
	Progress       float64
}

type hostExecState struct {
	Command    string
	RunAs      string
	Running    bool
	Stdout     string
	Stderr     string
	ExitCode   int
	Err        string
	Started    time.Time
	DurationMs int64
	Cancel     func()
}

type desk struct {
	app *App
	win *mygo.Window
	// clipboardWrite is replaced by tests; nil uses the system clipboard.
	clipboardWrite func(string)
	// quitConfirm is replaced by tests; nil shows the in-app confirmation.
	quitConfirm func(title, message, detail string) bool

	quitModal      quitPromptState
	closePrompting atomic.Bool
	shutdownOnce   sync.Once
	shuttingDown   bool

	hosts          []HostSummary
	selection      ui.Selection[string]
	multiSelecting bool

	mu             sync.Mutex
	status         map[string]string
	connInfo       map[string]ConnectResult
	screen         string
	current        string
	currentSession string
	search         string
	lastError      string

	section          string
	sidePanel        string
	sidePanelTab     string
	sidePanelByTab   map[string]string
	sidePanelWidth   float32
	minWindowW       int
	minWindowH       int
	windowGrowQueued bool
	hostStats        map[string]*hostStatsState
	sidebarList      ui.ListState

	flows            []OrchestrationConfig
	currentFlow      string
	flowDraft        OrchestrationConfig
	flowSearch       string
	flowArtifactText string
	taskRunning      bool
	taskStopping     bool
	taskDoneCh       chan struct{}
	taskHosts        map[string]*taskHostState
	taskOrder        []string
	taskDone         int
	taskTotal        int
	taskRunID        string
	taskStarted      time.Time
	taskCancel       func()
	taskHostCancels  map[string]context.CancelFunc
	taskResult       string
	flowList         ui.ListState
	flowScroll       ui.ScrollState
	flowRightScroll  ui.ScrollState

	tasks           []TaskConfig
	currentTask     string
	taskDraft       TaskConfig
	taskSearch      string
	taskList        ui.ListState
	taskScroll      ui.ScrollState
	taskRightScroll ui.ScrollState

	hostTable   ui.ListState
	overviewAt  int
	serialPorts []string
	hostDrag    hostDragState
	hostRects   map[string]ui.Rect
	groupRects  map[string]ui.Rect

	termFocus         string
	terms             map[string]*termState
	tabs              []workTab
	tabDrag           tabDragState
	tabRects          map[string]ui.Rect
	lastTermTab       string
	termViewMode      string
	commandText       string
	commandTarget     string
	blockRunBusy      atomic.Bool
	dockHeight        float32
	bottomPanel       string
	commandsModal     bool
	commandForm       commandForm
	commandEditor     ui.Handle
	commandResetCaret bool
	blockInsertOpen   bool
	blockSecretPicker bool
	blockSecretQuery  string
	commandSelStart   int
	commandSelEnd     int
	commandsErr       string
	secretModal       bool
	secretForm        secretForm
	expandedGroups    map[string]bool
	hostExec          map[string]*hostExecState
	groupPick         string

	batchRunID     string
	batchGroupPick string

	locals       map[string]*localSession
	currentLocal string
	localSeq     int

	leftCollapsed    bool
	filesHost        string
	filesSession     string
	filesKey         string
	filesDir         string
	filesHome        string
	filesParent      string
	dirCache         map[string]directoryCacheEntry
	files            []FileEntry
	filesErr         string
	filesLoading     bool
	filesLoaded      bool
	filesSeq         int
	fileTable        ui.ListState
	fileAt           int
	fileBusy         string
	filePanels       map[string]filePanelState
	editor           *editorWindow
	detachedTabs     map[string]*detachedTabWindow
	detachedMergeTab string
	transfers        []*transferTask
	transferSeq      int
	transferRunning  bool
	transferHold     bool

	hostModal bool
	hostForm  hostForm

	credentials []CredentialView
	credErr     string
	credModal   bool
	credForm    credentialForm

	settings    Settings
	settingsTab string
	settingsErr string
	settingsMsg string
	syncBusy    bool

	mqttPassword      string
	mqttClearPassword bool
	mqttShowPassword  bool

	agentKeyInput string
	agentKeyShow  bool
	agentKeyMsg   string
	agentKeyErr   bool

	csvModal bool
	csvPath  string
	csvData  hostimport.HostImport
	csvErr   string
	csvSel   map[int]bool
	csvGroup string

	prompt  promptState
	confirm confirmState

	pastePrompt pastePromptState

	authModal  bool
	authHostID string

	hostKeyModal   bool
	hostKeyCurrent *hostKeyPromptRequest
	hostKeyQueue   []*hostKeyPromptRequest
	authPassword   string
	authShow       bool
	authRemember   bool
	authErr        string
	authBusy       bool

	batchTab       int
	batchKind      string
	batchRunning   bool
	batchIds       []string
	batchOrder     []string
	batch          map[string]*batchHostState
	batchCancel    func()
	batchDone      int
	batchTotal     int
	batchStarted   time.Time
	execCommand    string
	batchAuthMode  string
	batchPassword  string
	batchExecAs    string
	batchRunAs     string
	uploadDir      string
	uploadPaths    []string
	batchOverwrite bool
	batchList      ui.ListState

	notice         string
	noticeErr      bool
	noticeAction   string
	noticeActionFn func()

	// crashLogPath is set from the user data directory. UI panics are appended
	// here instead of silently terminating a GUI build.
	crashLogPath string
	// transferQueuePath stores unfinished transfer descriptions across restarts.
	transferQueuePath string
	// uiMu serializes headless rendering with callbacks that arrive from
	// background workers. A real window routes Update through the UI thread;
	// windowless tests and screenshots do not, and term/emulator state is not
	// internally synchronized.
	uiMu sync.Mutex
}

func newDesk(dir string) (*desk, error) {
	app, err := NewApp(dir)
	if err != nil {
		return nil, err
	}
	crashLogPath := filepath.Join(dir, "logs", "crash.log")
	if logDir, err := mygo.App.Path(mygo.PathLogs); err == nil && logDir != "" {
		// MyGo's runtime writer and the recovered-panic path should land in
		// the same file; otherwise a user checks one log and sees 0 bytes
		// while a panic was recorded in the other.
		crashLogPath = filepath.Join(logDir, "crash.log")
	}
	d := &desk{
		app:               app,
		crashLogPath:      crashLogPath,
		transferQueuePath: filepath.Join(dir, "transfer-queue.json"),
		status:            map[string]string{},
		connInfo:          map[string]ConnectResult{},
		terms:             map[string]*termState{},
		hostRects:         map[string]ui.Rect{},
		groupRects:        map[string]ui.Rect{},
		expandedGroups:    map[string]bool{},
		hostExec:          map[string]*hostExecState{},
		hostStats:         map[string]*hostStatsState{},
		batch:             map[string]*batchHostState{},
		locals:            map[string]*localSession{},
		taskHosts:         map[string]*taskHostState{},
		section:           "hosts",
		batchAuthMode:     "",
		batchExecAs:       ExecAsUser,
		commandTarget:     "active",
		dockHeight:        defaultDockHeight,
		sidePanelWidth:    defaultRightPanelW,
		settingsTab:       "terminal",
		screen:            screenOverview,
		fileAt:            -1,
		overviewAt:        -1,
	}
	d.settings = app.store.Settings()
	SetLanguage(d.settings.Language)
	d.termViewMode = normalizeTerminalView(d.settings.TerminalView)
	d.reloadHosts()
	d.reloadFlows()
	d.reloadTasks()
	d.reloadCredentials()
	d.uploadDir = "."
	d.restoreTransferQueue()
	app.agents.SetNotify(func(ev agentproto.AgentEvent) {
		d.update(func() {
			if ev.Kind == "host" || ev.NewHost {
				d.reloadHosts()
			} else {
				d.syncAgentStatuses()
			}
		})
	})
	app.agents.Start()
	d.syncAgentStatuses()
	return d, nil
}

// newDeskWithSSHSync is the production constructor. It syncs the local
// OpenSSH config before the window opens; newDesk stays side-effect free for
// tests.
func newDeskWithSSHSync(dir string) (*desk, error) {
	d, err := newDesk(dir)
	if err != nil {
		return nil, err
	}
	d.app.hub.SetHostKeyPrompt(d.promptHostKey)
	group := strings.TrimSpace(d.settings.SSHConfigGroup)
	if group == "" {
		group = "ssh_config"
		d.settings.SSHConfigGroup = group
		_ = d.app.store.SetSettings(d.settings)
	}
	_ = d.app.store.AddGroup(group)
	path := d.settings.SSHConfigPath
	if strings.TrimSpace(path) == "" {
		path = defaultSSHConfigPath()
	}
	if _, err := (&Hosts{app: d.app}).SyncSSHConfig(path, group); err == nil {
		d.reloadHosts()
	}
	return d, nil
}
func (d *desk) reloadHosts() {
	hosts := (&Hosts{app: d.app}).List()
	if hosts == nil {
		hosts = []HostSummary{}
	}
	d.hosts = hosts
	d.hosts = sortedHosts(d.hosts)
	if d.groupPick != "" && d.groupPick != "选择分组" {
		found := false
		for _, g := range d.hostGroups() {
			if g == d.groupPick {
				found = true
				break
			}
		}
		if !found {
			d.groupPick = ""
		}
	}
	if d.overviewAt >= len(d.hosts) {
		d.overviewAt = -1
	}
	valid := map[string]bool{}
	for _, h := range hosts {
		valid[h.ID] = true
		if d.status[h.ID] == "" {
			if st := d.app.hub.Status(h.ID); st.Connected {
				d.status[h.ID] = "connected"
			}
		}
	}
	for id := range d.selection.All() {
		if !valid[id] {
			d.selection.Remove(id)
		}
	}
	d.normalizeSelectionMode()
	d.syncAgentStatuses()
}

func sortedHosts(in []HostSummary) []HostSummary {
	out := append([]HostSummary(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		gi, gj := strings.ToLower(out[i].Group), strings.ToLower(out[j].Group)
		if gi != gj {
			return gi < gj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func (d *desk) host(id string) (HostSummary, bool) {
	for _, h := range d.hosts {
		if h.ID == id {
			return h, true
		}
	}
	if d.app != nil && d.app.store != nil && d.app.store.IsTempHost(id) {
		if hc, err := d.app.store.Host(id); err == nil {
			return d.app.summary(hc), true
		}
	}
	return HostSummary{}, false
}

func (d *desk) filteredHosts() []HostSummary {
	q := strings.ToLower(strings.TrimSpace(d.search))
	if q == "" {
		return d.hosts
	}
	out := make([]HostSummary, 0, len(d.hosts))
	for _, h := range d.hosts {
		hay := strings.ToLower(h.Name + " " + h.Address + " " + h.Group + " " + h.Username)
		if strings.Contains(hay, q) {
			out = append(out, h)
		}
	}
	return out
}

func (d *desk) selectedHosts() []HostSummary {
	var out []HostSummary
	for _, h := range d.hosts {
		if d.selection.Has(h.ID) {
			out = append(out, h)
		}
	}
	return out
}

func (d *desk) selectedIDs() []string {
	out := make([]string, 0, d.selection.Len())
	for _, h := range d.selectedHosts() {
		out = append(out, h.ID)
	}
	return out
}

// selectSingleHost highlights one row without entering the multi-select UI.
// A plain click must never open a session; only a double click connects.
func (d *desk) selectSingleHost(id string) {
	d.selection.Clear()
	d.selection.Add(id)
	d.multiSelecting = false
}

func (d *desk) clearHostSelection() {
	d.selection.Clear()
	d.multiSelecting = false
}

func (d *desk) normalizeSelectionMode() {
	if d.selection.Len() == 0 {
		d.multiSelecting = false
	}
}

// openHostPrimary is the row-level "open" action: SSH-like hosts go straight
// to their terminal, while FTP hosts open the file manager. The old empty
// host workspace is still reachable from a terminal's host menu, but it is no
// longer an extra click on the way to a usable session.
// openHostPrimary is used by the row connect button, batch connect and
// double click. Opening a host that already has a live terminal always adds
// another session; it never reuses or merely focuses an existing one.
func (d *desk) openHostPrimary(h HostSummary) {
	if !hostproto.IsFTP(h.Protocol) && d.hostConnected(h.ID) {
		d.openNewHostSession(h.ID)
		return
	}
	d.openHost(h.ID)
	if !hostproto.IsFTP(h.Protocol) {
		d.openTerminal(h.ID)
	}
}

func (d *desk) openHostDoubleClick(h HostSummary) {
	d.openHostPrimary(h)
}

// connectHosts opens every selected host. Each connection keeps its own tab
// and runs independently; the last host becomes the visible tab.
func (d *desk) connectHosts(ids []string) {
	ids = uniqueNonEmptyIDs(ids)
	if len(ids) == 0 {
		return
	}
	hosts := make([]HostSummary, 0, len(ids))
	for _, id := range ids {
		if h, ok := d.host(id); ok {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) == 0 {
		return
	}
	if len(hosts) > 1 {
		d.toast(fmt.Sprintf(L("正在连接 %d 台主机"), len(hosts)))
	}
	for _, h := range hosts {
		d.openHostPrimary(h)
		if d.win == nil {
			d.waitAttemptSettled(d.sessionForHost(h.ID), 5*time.Second)
		}
	}
	d.clearHostSelection()
}

// waitAttemptSettled lets windowless tests wait until the connection attempt
// has applied its UI state. The real UI serializes these callbacks on the
// window event loop, so this wait is only needed when d.win is nil.
func (d *desk) waitAttemptSettled(session string, timeout time.Duration) {
	if d.win != nil {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ts := d.terms[session]; ts != nil && ts.attemptSettled.Load() {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func (d *desk) update(fn func()) {
	// A native Update/Invalidate call can itself panic if AppKit freed the
	// surface underneath a window that is being closed. Recover around the
	// whole entry point, not only the user callback, so that lifetime bug
	// cannot turn into an exit(2) with no stderr in a packaged app.
	defer d.recoverCrash("update.native")
	safe := func() {
		defer d.recoverCrash("update")
		fn()
	}
	// A callback can arrive after the main window closed, while the app is
	// still finishing its auxiliary windows. Posting to that destroyed window
	// can panic inside the native surface; run the callback under uiMu
	// instead, where it is harmless.
	if d.win != nil && !d.win.IsDestroyed() {
		d.win.Update(func() {
			safe()
			d.refreshAuxWindows()
		})
		return
	}
	d.uiMu.Lock()
	defer d.uiMu.Unlock()
	safe()
}

// refreshAuxWindows asks the editor and detached terminal windows to build
// again after shared state changed. Only the main window runs update
// callbacks; auxiliary windows just repaint from the state it changed.
func (d *desk) refreshAuxWindows() {
	if d.shuttingDown {
		return
	}
	invalidate := func(w *mygo.Window, where string) {
		if w == nil || w.IsDestroyed() {
			return
		}
		// A window can be closed between the check and the native call, and
		// a stale surface must never take the whole app down with it.
		defer d.recoverCrash(where)
		w.Invalidate()
	}
	if w := d.editor; w != nil {
		invalidate(w.Win, "window.editor.invalidate")
	}
	for _, dw := range d.detachedTabs {
		if dw != nil {
			invalidate(dw.Win, "window.detached.invalidate")
		}
	}
}

// invalidate asks for one frame after state changed outside an input event,
// such as a native window close. UI input already rebuilds the view.
func (d *desk) invalidate() {
	if d.shuttingDown {
		return
	}
	if d.win != nil && !d.win.IsDestroyed() {
		d.win.Invalidate()
	}
	d.refreshAuxWindows()
}

// invalidateTerminalFrames drops the terminal row bitmap cache for every open
// terminal. Tab switches and window focus changes use it so the first frame
// after a surface change repaints the terminal instead of compositing row
// canvases whose GPU textures may be stale.
func (d *desk) invalidateTerminalFrames() {
	for _, ts := range d.terms {
		ts.invalidateFrame()
	}
	for _, ls := range d.locals {
		if ls != nil && ls.Term != nil {
			ls.Term.invalidateFrame()
		}
	}
}

// releaseTerminalFrames drops the row canvases while the app is not visible.
// Releasing, rather than only marking them dirty, is what survives a GPU
// surface that macOS discarded while the app was in the background: the next
// activation builds fresh canvases and paints them in full, instead of
// compositing the old textures once and leaving the terminal garbled until a
// click forces another repaint.
func (d *desk) releaseTerminalFrames() {
	if d == nil || d.shuttingDown {
		return
	}
	for _, ts := range d.terms {
		ts.releaseFrameCache()
	}
	for _, ls := range d.locals {
		if ls != nil && ls.Term != nil {
			ls.Term.releaseFrameCache()
		}
	}
}

// invalidateTerminalView is the one path native window events use. It guards
// against a window surface that AppKit has already freed (the first responder
// warning macOS logs during a restored window is the same lifetime hazard),
// and repaints once more after the compositor has put the window back on
// screen. The first invalidation can be consumed by an offscreen frame while
// the window is still hidden; that frame clears the dirty flag and the next
// visible frame composites the stale row textures, which is the occasional
// garbled terminal the user sees until a click repaints it.
func (d *desk) invalidateTerminalView(where string) {
	if d == nil {
		return
	}
	defer d.recoverCrash(where)
	if d.shuttingDown {
		return
	}
	d.invalidateTerminalFrames()
	d.invalidate()
	d.scheduleTerminalRepaintBurst()
}

// scheduleTerminalRepaintBurst queues two post-activation repaints. The delay
// is deliberately small: it must land after AppKit has ordered the window in
// and drawn its first visible frame, but before the user notices stale glyphs.
func (d *desk) scheduleTerminalRepaintBurst() {
	for _, delay := range []time.Duration{120 * time.Millisecond, 480 * time.Millisecond} {
		time.AfterFunc(delay, func() {
			d.update(func() {
				if d == nil || d.shuttingDown {
					return
				}
				d.invalidateTerminalFrames()
				d.invalidate()
			})
		})
	}
}

// terminalFrameCacheBudget bounds the row bitmaps kept for terminals that are
// not on screen. One 4K terminal's rows are about one full-screen RGBA bitmap;
// without a budget, a user who leaves many tabs open keeps one such bitmap per
// tab alive. Visible terminals are never released, even above the budget.
const terminalFrameCacheBudget int64 = 96 << 20

func (d *desk) allTermStates() []*termState {
	seen := map[*termState]bool{}
	out := make([]*termState, 0, len(d.terms)+len(d.locals))
	add := func(ts *termState) {
		if ts != nil && !seen[ts] {
			seen[ts] = true
			out = append(out, ts)
		}
	}
	for _, ts := range d.terms {
		add(ts)
	}
	for _, ls := range d.locals {
		if ls != nil {
			add(ls.Term)
		}
	}
	return out
}

func (d *desk) visibleTermStates() map[*termState]bool {
	visible := map[*termState]bool{}
	add := func(ts *termState) {
		if ts != nil {
			visible[ts] = true
		}
	}
	switch d.screen {
	case screenHost:
		add(d.terms[d.currentSession])
	case screenLocal:
		if ls := d.locals[d.currentLocal]; ls != nil {
			add(ls.Term)
		}
	case screenTerms:
		for _, t := range d.terminalTabs() {
			switch t.Kind {
			case "host":
				add(d.terms[tabSession(t)])
			case "local":
				if ls := d.locals[t.HostID]; ls != nil {
					add(ls.Term)
				}
			}
		}
	}
	for _, dw := range d.detachedTabs {
		if dw == nil || dw.Closing {
			continue
		}
		i := d.tabIndex(dw.TabID)
		if i < 0 {
			continue
		}
		t := d.tabs[i]
		switch t.Kind {
		case "host":
			add(d.terms[tabSession(t)])
		case "local":
			if ls := d.locals[t.HostID]; ls != nil {
				add(ls.Term)
			}
		}
	}
	return visible
}

// trimTerminalFrameCaches releases the oldest hidden row caches once their
// estimated total exceeds the budget. It is cheap when there is nothing to do,
// so tab switches and screen changes can call it directly.
func (d *desk) trimTerminalFrameCaches() {
	visible := d.visibleTermStates()
	type candidate struct {
		ts   *termState
		size int64
		used time.Time
	}
	total := int64(0)
	hidden := make([]candidate, 0, len(d.terms)+len(d.locals))
	for _, ts := range d.allTermStates() {
		size := ts.frameCacheBytes()
		if size == 0 {
			continue
		}
		total += size
		if !visible[ts] {
			hidden = append(hidden, candidate{ts: ts, size: size, used: ts.frameLastUsed})
		}
	}
	if total <= terminalFrameCacheBudget || len(hidden) == 0 {
		return
	}
	sort.Slice(hidden, func(i, j int) bool {
		return hidden[i].used.Before(hidden[j].used)
	})
	for _, c := range hidden {
		c.ts.releaseFrameCache()
		total -= c.size
		if total <= terminalFrameCacheBudget {
			return
		}
	}
}

func (d *desk) toast(msg string) {
	d.notice, d.noticeErr = msg, false
	d.noticeAction, d.noticeActionFn = "", nil
}

func (d *desk) toastErr(msg string) {
	d.notice, d.noticeErr = msg, true
	d.noticeAction, d.noticeActionFn = "", nil
}

func (d *desk) showPendingToast(c *ui.Context) {
	if d.notice == "" {
		return
	}
	msg, isErr := d.notice, d.noticeErr
	action, actionFn := d.noticeAction, d.noticeActionFn
	d.notice, d.noticeAction, d.noticeActionFn = "", "", nil
	if isErr {
		c.AddToast(ui.Toast{Title: msg, Type: "error", Timeout: 6 * time.Second, Action: action, OnAction: actionFn})
	} else {
		c.AddToast(ui.Toast{Title: msg, Timeout: 3 * time.Second, Action: action, OnAction: actionFn})
	}
}

// appShortcuts registers the window-wide keys. Dialogs build their own
// shortcuts, so a save in the file editor wins over the page shortcut.
func (d *desk) appShortcuts(c *ui.Context) {
	c.OnWindowShortcut(ui.Cmd, ui.KeyN, func() { d.openNewHost() })
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyN, func() { d.newFlow() })
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyT, func() { d.newTask() })
	c.OnWindowShortcut(ui.Cmd, ui.KeyS, func() {
		switch d.screen {
		case screenSettings:
			d.saveSettings(false)
		case screenFlow:
			d.saveFlowDraft(false)
		case screenTask:
			if d.taskRunning {
				d.toastErr(L("任务正在运行，保存不会生效"))
				return
			}
			d.saveTaskDraft(false)
		}
	})
	reconnectShortcut := func() {
		if d.screen != screenHost && d.screen != screenTerms {
			return
		}
		if d.current == "" {
			return
		}
		h, ok := d.host(d.current)
		if !ok {
			return
		}
		if hostproto.IsFTP(h.Protocol) {
			d.loadFiles(d.current, d.filesDir)
			return
		}
		ts := d.terms[d.sessionForHost(d.current)]
		live := d.screen == screenHost && ts != nil && ts.shellWriter() != nil
		if live {
			switch d.sidePanel {
			case sidePanelFiles:
				d.loadFiles(d.current, d.filesDir)
				return
			case sidePanelStats:
				d.loadHostStats(h, true)
				return
			}
		}
		d.reconnectHost(d.current)
	}
	c.OnWindowShortcut(ui.Cmd, ui.KeyR, reconnectShortcut)
	if ui.Ctrl != ui.Cmd {
		// On macOS Cmd+R is the app shortcut. Also accept the literal Ctrl+R
		// asked for by keyboard users, but leave it to a focused live shell so
		// readline's reverse search still works.
		c.OnWindowShortcut(ui.Ctrl, ui.KeyR, func() {
			if ts := d.terms[d.sessionForHost(d.current)]; ts != nil && ts.shellWriter() != nil {
				return
			}
			reconnectShortcut()
		})
	}
}

// windowMinimum keeps the OS resize floor in step with the visible chrome.
// With both sidebars collapsed only the 80px of icon rails and the terminal
// remain, so the window can shrink to a normal terminal size; expanding a
// sidebar raises the floor again instead of squeezing the terminal to nothing.
func (d *desk) windowMinimum() (int, int) {
	left := int(leftRailWidth)
	if !d.leftCollapsed {
		left += int(leftSidebarWidth)
	}
	// The right drawer is a real dock. Its minimum keeps the Split pane
	// usable when the window is resized, while the divider can still widen it
	// up to maxRightPanelWidth.
	right := int(rightRailWidth)
	if d.sidePanel != "" {
		right += int(minRightPanelWidth)
	}
	width := left + right + int(terminalMinWidth)
	height := 300
	if d.sidePanel != "" && height < 440 {
		height = 440
	}
	switch d.screen {
	case screenHost, screenLocal, screenTerms:
		if d.screen == screenTerms && len(d.terminalTabs()) > 1 && width < 640 {
			width = 640
		}
	default:
		if width < 760 {
			width = 760
		}
		if height < 540 {
			height = 540
		}
	}
	if width < 360 {
		width = 360
	}
	if height < 300 {
		height = 300
	}
	return width, height
}

func (d *desk) syncWindowMinimum() {
	w, h := d.windowMinimum()
	if d.win == nil {
		d.minWindowW, d.minWindowH = w, h
		return
	}
	if w != d.minWindowW || h != d.minWindowH {
		d.minWindowW, d.minWindowH = w, h
		d.win.SetMinimumSize(w, h)
	}
	cw, ch := d.win.Size()
	if cw <= 0 || ch <= 0 || (cw >= w && ch >= h) {
		return
	}
	// Resizing a native window from inside the frame callback is re-entrant:
	// Windows dispatches WM_SIZE immediately, which can rebuild the same view
	// while its element tree is still being created. Collapsing the SFTP
	// drawer lowers the minimum and used to hit this path. Grow after the
	// current frame instead, and coalesce repeated requests.
	if d.windowGrowQueued {
		return
	}
	d.windowGrowQueued = true
	d.update(func() {
		d.windowGrowQueued = false
		if d.win == nil {
			return
		}
		nw, nh := d.windowMinimum()
		cw, ch := d.win.Size()
		if cw <= 0 || ch <= 0 || (cw >= nw && ch >= nh) {
			return
		}
		if cw < nw {
			cw = nw
		}
		if ch < nh {
			ch = nh
		}
		d.win.SetSize(cw, ch)
	})
}

func (d *desk) view(c *ui.Context) {
	if d.win == nil {
		d.uiMu.Lock()
		defer d.uiMu.Unlock()
	}
	defer d.recoverCrash("view")
	d.viewContent(c)
}

func (d *desk) viewContent(c *ui.Context) {
	applyModernTheme(c, d.settings.Theme)
	d.syncWindowMinimum()
	d.showPendingToast(c)
	d.appShortcuts(c)
	ui.Row(c).Fill().Clip().Children(func() {
		d.sidebar(c)
		d.main(c)
	})
	d.hostModalView(c)
	d.csvImportView(c)
	d.credentialModalView(c)
	d.fileEditorView(c)
	d.commandsModalView(c)
	d.blockSecretPickerView(c)
	d.authModalView(c)
	d.hostKeyModalView(c)
	d.promptView(c)
	d.confirmView(c)
	d.pastePromptView(c)
	d.quitModalView(c)
}

func (d *desk) sidebar(c *ui.Context) {
	t := c.Theme()
	width := leftRailWidth
	if !d.leftCollapsed {
		width += leftSidebarWidth
	}
	ui.Row(c).Width(width).FillHeight().Background(t.Background).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		d.leftNav(c)
		if d.leftCollapsed {
			return
		}
		switch d.section {
		case "flows":
			d.flowSidebar(c)
			return
		case "tasks":
			d.taskSidebar(c)
			return
		}
		d.hostSidebar(c)
	})
}

func (d *desk) leftNav(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(leftRailWidth).FillHeight().Padding(4, 4).Gap(4).Children(func() {
		home := ui.Row(c).Size(28, 28).Radius(8).Background(t.Accent).AlignItems(ui.Center).Justify(ui.Center).
			Children(func() {
				ui.Icon(c, iconTerminal).Size(15, 15).TextColor(t.AccentText)
			})
		home.Tooltip(d.homeTooltip())
		if home.Clicked() {
			d.homeAction()
		}
		ui.Box(c).Height(2)
		nav := func(icon *ui.SVG, label, section string) {
			active := d.section == section && d.screen != screenSettings
			btn := ui.Column(c).Size(34, 36).Radius(8).Padding(2, 1).
				AlignItems(ui.Center).Justify(ui.Center).Gap(1).Border(0, t.Border)
			if active {
				btn.Background(t.Accent.Alpha(0.10))
			}
			btn.Children(func() {
				ui.Icon(c, icon).Size(13, 13).TextColor(ternary(active, t.Accent, t.TextMuted))
				ui.Text(c, label).FontSize(9).NoWrap().TextColor(ternary(active, t.Accent, t.TextMuted))
			})
			tip := label
			if active {
				if section == "hosts" && d.screen == screenOverview {
					if _, ok := d.lastTerminalTab(); ok {
						tip = label + L("：返回当前终端")
					} else if d.leftCollapsed {
						tip = label + L("：展开左侧列表")
					} else {
						tip = label + L("：收起左侧列表")
					}
				} else if d.leftCollapsed {
					tip = label + L("：展开左侧列表")
				} else {
					tip = label + L("：收起左侧列表")
				}
			}
			btn.Tooltip(tip)
			btn.OnClick(func() {
				if active {
					// On the overview the host entry is already "active", but the
					// useful action is returning to the open terminal rather than
					// hiding the list the user is about to leave.
					if d.screen == screenOverview && d.restoreLastTerminal() {
						return
					}
					d.leftCollapsed = !d.leftCollapsed
					return
				}
				d.leftCollapsed = false
				switch section {
				case "flows":
					d.openFlows()
				case "tasks":
					d.openTasks()
				default:
					d.openHostsSection()
				}
			})
			if btn.Hovered() && !active {
				btn.Background(t.SurfaceHover)
			}
		}
		nav(iconServer, L("主机"), "hosts")
		nav(iconLayers, L("编排"), "flows")
		nav(iconPlay, L("任务"), "tasks")
		ui.Row(c).Grow(1)
		btn := ui.Column(c).Size(34, 34).Radius(8).Padding(2, 1).Border(0, t.Border).
			AlignItems(ui.Center).Justify(ui.Center).Gap(1)
		btn.Children(func() {
			ui.Icon(c, iconSettings).Size(13, 13).TextColor(t.TextMuted)
			ui.Text(c, L("设置")).FontSize(9).NoWrap().TextColor(t.TextMuted)
		})
		btn.OnClick(func() { d.openSettings() })
		if btn.Hovered() {
			btn.Background(t.SurfaceHover)
		}
	})
}

func (d *desk) openHostsSection() {
	d.leftCollapsed = false
	d.section = "hosts"
	if d.current != "" {
		if _, ok := d.host(d.current); ok {
			d.openHost(d.current)
			return
		}
	}
	d.goOverview()
}

func (d *desk) hostSidebar(c *ui.Context) {
	t := c.Theme()
	d.hostRects = map[string]ui.Rect{}
	d.groupRects = map[string]ui.Rect{}
	ui.Column(c).Width(leftSidebarWidth).FillHeight().Children(func() {
		ui.Row(c).Padding(12, 10, 8, 10).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				ui.Text(c, "Fletra").FontSize(16).Bold()
				ui.Text(c, L("编排 · 终端 · 文件")).FontSize(9).TextColor(t.TextMuted)
			})
			if iconButtonSmall(c, iconChevronLeft, L("收起左侧列表")).Clicked() {
				d.leftCollapsed = true
			}
		})
		ui.TextInput(c, &d.search).Height(32).Placeholder(L("搜索名称、地址、分组")).Label(L("搜索主机")).Padding(0, 12, 4, 10)

		groups := d.hostGroups()
		ui.Row(c).Padding(12, 3).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("主机")).FontSize(10).Bold().TextColor(t.TextMuted).Grow(1)
			ui.Textf(c, L("%d 台 · %d 组"), len(d.hosts), len(groups)).FontSize(11).TextColor(t.TextMuted)
		})

		rows := d.sideRows()
		d.sidebarList.Key = func(i int) any {
			if i < 0 || i >= len(rows) {
				return ""
			}
			return rows[i].key
		}
		d.sidebarList.Label = func(i int) string {
			if i < 0 || i >= len(rows) {
				return ""
			}
			return rows[i].label
		}
		list := ui.List(c, &d.sidebarList, len(rows), func(i int) {
			d.sideRowView(c, rows[i])
		}).Grow(1).Padding(0, 5, 0, 0)
		// Right-clicking the empty part of the list is a top-level action:
		// create a group, or create an ungrouped connection.
		list.PopoverMenu(func(m *ui.Menu) {
			if m.Item(L("新建分组")).Icon(groupMenuNew).Chosen() {
				d.promptNewGroup(nil)
			}
			if m.Item(L("新建连接")).Icon(groupMenuNewHost).Chosen() {
				d.openNewHostInGroup("")
			}
		})
		if n := len(d.hosts); n > 0 {
			hint := L("单击选中 · 双击连接")
			if d.multiSelecting {
				hint = L("勾选复选框增减 · 右键连接或删除")
			}
			ui.Text(c, hint).FontSize(9).TextColor(t.TextMuted).MaxLines(2).Padding(12, 0, 12, 3)
		}

		divider(c)
		ui.Column(c).Padding(10).Gap(6).Children(func() {
			if d.multiSelecting {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Badge(c, fmt.Sprintf("%d", d.selection.Len())).Background(t.Accent).TextColor(t.AccentText)
					ui.Text(c, L("台主机已选择")).FontSize(12).TextColor(t.TextMuted).Grow(1)
					if ui.Button(c, L("清空")).Clicked() {
						d.clearHostSelection()
					}
				})
				ui.Row(c).Gap(6).Children(func() {
					if ui.Button(c, L("批量操作")).Grow(1).Clicked() {
						d.openBatch(0)
						return
					}
					if primaryIconButton(c, iconPlug, L("连接所选")).Grow(1).Clicked() {
						d.connectHosts(d.selectedIDs())
					}
				})
			}
			ui.Row(c).Gap(7).Children(func() {
				if primaryIconButton(c, iconPlus, L("新建主机")).Grow(1).Clicked() {
					d.openNewHost()
				}
				if labeledIconButton(c, iconPlay, L("任务")).Clicked() {
					d.openTasks()
				}
			})
		})
	})
	if d.hostDrag.active {
		d.hostDragGhost(c)
	}
}

type sideRow struct {
	key   string
	label string
	group string
	host  *HostSummary
}

func (d *desk) sideRows() []sideRow {
	q := strings.ToLower(strings.TrimSpace(d.search))
	matched := map[string]bool{}
	for _, h := range d.filteredHosts() {
		matched[h.ID] = true
	}
	var out []sideRow
	addGroup := func(group, name string) {
		hosts := d.hostsInGroup(group)
		visible := make([]HostSummary, 0, len(hosts))
		for _, h := range hosts {
			if q == "" || matched[h.ID] {
				visible = append(visible, h)
			}
		}
		if q != "" && len(visible) == 0 {
			return
		}
		out = append(out, sideRow{
			key:   "g:" + group,
			label: name,
			group: group,
		})
		if !d.groupExpanded(group) {
			return
		}
		for i := range visible {
			hh := visible[i]
			out = append(out, sideRow{
				key:   "h:" + hh.ID,
				label: hh.Name,
				group: group,
				host:  &hh,
			})
		}
	}
	addGroup("", L("未分组"))
	for _, g := range d.hostGroups() {
		addGroup(g, g)
	}
	return out
}

func (d *desk) groupExpanded(group string) bool {
	if strings.TrimSpace(d.search) != "" {
		return true
	}
	if v, ok := d.expandedGroups[group]; ok {
		return v
	}
	return true
}

func (d *desk) toggleGroup(group string) {
	d.expandedGroups[group] = !d.groupExpanded(group)
}

func multiSelectModifier(mods ui.Modifiers) bool {
	return mods&ui.Cmd != 0 || mods&ui.Super != 0
}

func (d *desk) setGroupSelection(group string, on bool) {
	for _, h := range d.hostsInGroup(group) {
		if on {
			d.selection.Add(h.ID)
		} else {
			d.selection.Remove(h.ID)
		}
	}
}

func (d *desk) groupSelectedCount(group string) int {
	n := 0
	for _, h := range d.hostsInGroup(group) {
		if d.selection.Has(h.ID) {
			n++
		}
	}
	return n
}

func (d *desk) sideRowView(c *ui.Context, sr sideRow) {
	if sr.host != nil {
		d.hostRowAt(c, *sr.host, 20)
		return
	}
	d.groupRow(c, sr.group, sr.label)
}

func (d *desk) groupRow(c *ui.Context, group, name string) {
	t := c.Theme()
	total := len(d.hostsInGroup(group))
	chosen := d.groupSelectedCount(group)
	expanded := d.groupExpanded(group)
	dropTarget := d.hostDrag.active && d.hostDrag.hasTarget && d.hostDrag.target == normalizeGroupName(group)
	nameColor := t.Text
	countColor := t.TextMuted
	if dropTarget {
		nameColor = t.Accent
		countColor = t.Accent
	}

	row := ui.Row(c).Padding(6, 7, 6, 7).Gap(5).AlignItems(ui.Center).Radius(9).Children(func() {
		degree := float32(0)
		if expanded {
			degree = 90
		}
		ui.Icon(c, iconChevron).Size(12, 12).TextColor(t.TextMuted).Rotate(degree)
		ui.Icon(c, iconFolder).Size(14, 14).TextColor(t.Accent)
		ui.Text(c, name).FontSize(12).Bold().TextColor(nameColor).SingleLine().Grow(1)
		if d.multiSelecting && chosen > 0 {
			ui.Badge(c, fmt.Sprintf("%d/%d", chosen, total)).Background(t.Accent.Alpha(0.1)).TextColor(t.Accent)
		} else {
			ui.Textf(c, "%d", total).FontSize(10).TextColor(countColor)
		}
		if d.multiSelecting {
			state := ui.CheckOff
			if total > 0 {
				switch {
				case chosen == total:
					state = ui.CheckOn
				case chosen > 0:
					state = ui.CheckMixed
				}
			}
			cb := ui.CheckboxState(c, &state, "").Label(L("选择本组") + " " + name).Disabled(total == 0)
			if cb.Changed() {
				if state == ui.CheckOn {
					d.expandedGroups[group] = true
				}
				d.setGroupSelection(group, state == ui.CheckOn)
				d.normalizeSelectionMode()
			}
		}
	})
	if dropTarget {
		row.Background(t.Accent.Alpha(0.18)).Border(1, t.Accent.Alpha(0.46))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Draw(func(_ *ui.Painter, r ui.Rect) {
		d.groupRects[group] = r
	})
	if row.Clicked() {
		if multiSelectModifier(row.ClickModifiers()) {
			d.multiSelecting = true
			if d.selection.Len() == 0 {
				d.expandedGroups[group] = true
			}
			d.setGroupSelection(group, !(total > 0 && chosen == total))
			d.normalizeSelectionMode()
			return
		}
		d.toggleGroup(group)
	}
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(L("新建连接")).Icon(groupMenuNewHost).Chosen() {
			d.openNewHostInGroup(group)
		}
		if m.Item(L("新建分组")).Icon(groupMenuNew).Chosen() {
			d.promptNewGroup(nil)
		}
		if m.Item(L("重命名分组")).Icon(groupMenuRename).Disabled(group == "").Chosen() {
			d.promptRenameGroup(group)
		}
		if m.Item(L("删除分组")).Icon(groupMenuDelete).Danger().Disabled(group == "").Chosen() {
			d.removeGroupNow(group)
		}
		m.Separator()
		if m.Item(L("导入主机到「") + name + "」").Chosen() {
			d.openCSVImportForGroup(group)
		}
		if m.Item(L("新建任务并选中整组")).Chosen() {
			if len(d.hostsInGroup(group)) == 0 {
				d.toastErr(L("该分组没有主机"))
			} else {
				d.newTaskForGroup(group)
			}
		}
	})
}

func (d *desk) hostRow(c *ui.Context, h HostSummary) {
	d.hostRowAt(c, h, 0)
}

func (d *desk) hostRowAt(c *ui.Context, h HostSummary, indent int) {
	t := c.Theme()
	current := (d.screen == screenHost || d.screen == screenTerms) && d.current == h.ID
	chosen := d.selection.Has(h.ID)
	st := d.status[h.ID]
	cursor := ui.CursorGrab
	if d.hostDrag.active && d.hostDrag.sourceID == h.ID {
		cursor = ui.CursorGrabbing
	}

	row := ui.Row(c).Padding(5, 7, 5, float32(8+indent)).Gap(7).AlignItems(ui.Center).Radius(9).Cursor(cursor).Children(func() {
		hostProtocolTile(c, hostproto.ProtocolOf(h), st, true)
		ui.Column(c).Gap(1).Grow(1).Children(func() {
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Text(c, h.Name).FontSize(12).SingleLine().Grow(1).Tooltip(L("拖动更换分组"))
				if h.HasKey {
					ui.Icon(c, iconKey).Size(12, 12).TextColor(t.TextMuted).Tooltip(h.AuthLabel)
				}
				if h.HasPassword {
					ui.Icon(c, iconLock).Size(12, 12).TextColor(t.TextMuted).Tooltip(h.AuthLabel)
				}
			})
			ui.Text(c, hostTileDetail(h)).FontSize(10).TextColor(t.TextMuted).SingleLine().
				Tooltip(hostProtocolLine(h))
		})
		if d.multiSelecting {
			cb := ui.Checkbox(c, &chosen, "").Label(L("选择 ") + h.Name)
			if cb.Changed() {
				if chosen {
					d.selection.Add(h.ID)
				} else {
					d.selection.Remove(h.ID)
				}
				d.normalizeSelectionMode()
			}
		}
	})
	if chosen {
		row.Background(t.Accent.Alpha(0.16))
	} else if current {
		row.Background(t.Accent.Alpha(0.10))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	if row.DoubleClicked() {
		d.selectSingleHost(h.ID)
		d.openHostDoubleClick(h)
		return
	}
	if row.Clicked() {
		if multiSelectModifier(row.ClickModifiers()) {
			d.multiSelecting = true
			if chosen {
				d.selection.Remove(h.ID)
			} else {
				d.selection.Add(h.ID)
			}
			d.normalizeSelectionMode()
			return
		}
		d.selectSingleHost(h.ID)
	}
	targets := []string{h.ID}
	multi := chosen && d.selection.Len() > 1
	if multi {
		targets = d.selectedIDs()
	}
	row.Draw(func(_ *ui.Painter, r ui.Rect) {
		d.hostRects[h.ID] = r
	})
	row.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			b := d.hostRects[h.ID]
			if b.W <= 0 {
				return false
			}
			if d.multiSelecting && ev.X > b.W-28 {
				return false
			}
			x, y := b.X+ev.X, b.Y+ev.Y
			d.hostDrag = hostDragState{
				sourceID: h.ID,
				ids:      hostDragIDs(d, h),
				startX:   x,
				startY:   y,
				pointerX: x,
				pointerY: y,
			}
			return false
		case ui.InputPointerMove:
			if d.hostDrag.sourceID != h.ID || ev.Button != 0 {
				return false
			}
			b, ok := d.hostRects[h.ID]
			if !ok {
				return false
			}
			x, y := b.X+ev.X, b.Y+ev.Y
			d.hostDrag.pointerX, d.hostDrag.pointerY = x, y
			if !d.hostDrag.active {
				dx, dy := x-d.hostDrag.startX, y-d.hostDrag.startY
				if dx*dx+dy*dy < 36 {
					return false
				}
				d.hostDrag.active = true
			}
			d.hostDrag.target, d.hostDrag.hasTarget = d.hostDropGroupAt(x, y)
			return true
		case ui.InputPointerUp:
			if d.hostDrag.sourceID != h.ID {
				return false
			}
			active := d.hostDrag.active
			ids := append([]string(nil), d.hostDrag.ids...)
			x, y := d.hostDrag.pointerX, d.hostDrag.pointerY
			if b, ok := d.hostRects[h.ID]; ok {
				x, y = b.X+ev.X, b.Y+ev.Y
			}
			group, hasTarget := d.hostDropGroupAt(x, y)
			d.hostDrag = hostDragState{}
			if active && !ev.Canceled && hasTarget {
				d.moveHostsToGroup(ids, group)
			}
			return active
		}
		return false
	})
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(L("连接")).Chosen() {
			d.connectHosts(targets)
		}
		// Editing applies to one host only, so a multi-selection leaves it out
		// instead of guessing which row the user meant.
		if len(targets) == 1 {
			if m.Item(L("编辑主机")).Chosen() {
				d.editHost(h)
			}
		}
		deleteLabel := L("删除")
		if hostproto.IsAgent(h.Protocol) && len(targets) == 1 {
			deleteLabel = L("隐藏")
		} else if multi {
			allAgents := true
			for _, id := range targets {
				hh, ok := d.host(id)
				if !ok || !hostproto.IsAgent(hh.Protocol) {
					allAgents = false
					break
				}
			}
			if allAgents {
				deleteLabel = L("隐藏")
			}
		}
		if m.Item(deleteLabel).Chosen() {
			d.confirmDeleteHosts(targets)
		}
	})
}

func (d *desk) main(c *ui.Context) {
	ui.Column(c).Grow(1).FillHeight().Clip().Children(func() {
		switch d.screen {
		case screenFlow, screenTask, screenBatch:
			d.mainHeader(c)
		}
		switch d.screen {
		case screenHost, screenTerms, screenLocal, screenBatch, screenSettings:
			if d.hasMainTabs() {
				d.tabBar(c)
			}
		}
		switch d.screen {
		case screenHost:
			d.hostView(c)
		case screenTerms:
			d.termsView(c)
		case screenFlow:
			d.flowView(c)
		case screenTask:
			d.taskView(c)
		case screenBatch:
			d.batchView(c)
		case screenLocal:
			d.localView(c)
		case screenSettings:
			d.settingsView(c)
		default:
			d.overviewView(c)
		}
	})
}

func (d *desk) mainHeader(c *ui.Context) {
	t := c.Theme()
	title, subtitle := L("总览"), L("所有主机与运行状态")
	switch d.screen {
	case screenHost:
		if h, ok := d.host(d.current); ok {
			title = h.Name
			subtitle = hostProtocolLine(h) + " · " + statusText(d.status[h.ID])
			if h.Group != "" {
				subtitle += " · " + h.Group
			}
		}
	case screenTerms:
		title = L("全部主机")
		syncState := L("同步输入关闭")
		if d.settings.SyncTerminalInput {
			syncState = L("同步输入开启")
		}
		subtitle = fmt.Sprintf(L("%d 个已打开终端 · %s"), len(d.terminalTabs()), syncState)
	case screenFlow:
		if strings.TrimSpace(d.flowDraft.Name) != "" {
			title = d.flowDraft.Name
		} else {
			title = L("新建编排包")
		}
		subtitle = fmt.Sprintf(L("%s 脚本 · %d 个输入文件 · 被 %d 个任务引用"), flowScriptLabel(d.flowDraft.ScriptType), len(d.flowDraft.InputFiles), len(d.flowTasks(d.flowDraft.ID)))
	case screenTask:
		if strings.TrimSpace(d.taskDraft.Name) != "" {
			title = d.taskDraft.Name
		} else {
			title = L("新建任务")
		}
		flowName := L("未选择编排包")
		if f, ok := d.flowByID(d.taskDraft.FlowID); ok {
			flowName = f.Name
		}
		subtitle = fmt.Sprintf(L("%s · %d 台主机"), flowName, d.taskTargetCount(d.taskDraft))
	case screenBatch:
		title = L("批量操作")
		subtitle = fmt.Sprintf(L("已选择 %d 台主机"), len(d.selectedHosts()))
	case screenLocal:
		title = L("本地终端")
		subtitle = L("当前电脑")
		if ls := d.currentLocalSession(); ls != nil {
			title = ls.Title
			if ls.ShellPath != "" {
				subtitle = ls.ShellPath + L(" · 当前电脑")
			}
			if h, ok := d.localBoundHost(ls); ok {
				subtitle = L("临时 SSH") + " · " + hostLogin(h) + " · " + hostProtocolLine(h)
			}
		}
	case screenSettings:
		title = L("设置")
		subtitle = L("终端、连接、凭据与日志偏好")
	}

	ui.Row(c).Padding(14, 22).Gap(12).AlignItems(ui.Center).Background(t.Background).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		if d.screen != screenOverview && d.screen != screenFlow && d.screen != screenTask {
			if iconButton(c, iconArrowLeft, L("返回总览")).Clicked() {
				d.goOverview()
			}
		}
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, title).FontSize(20).Bold().SingleLine()
			ui.Text(c, subtitle).FontSize(11).TextColor(t.TextMuted).SingleLine()
		})
		if d.screen == screenTask {
			taskRunStateBadge(c, d, d.taskDraft)
		}

		if len(d.tabs) == 0 && d.screen != screenFlow && d.screen != screenTask {
			if iconButton(c, iconTerminal, L("新建本地终端")).Clicked() {
				d.openLocalTerminal()
			}
		}

		switch d.screen {
		case screenOverview:
			if labeledIconButton(c, iconSettings, L("设置")).Clicked() {
				d.openSettings()
			}
			if primaryIconButton(c, iconPlus, L("新建主机")).Clicked() {
				d.openNewHost()
			}
		case screenHost:
			if h, ok := d.host(d.current); ok {
				if labeledIconButton(c, iconEdit, L("编辑")).Clicked() {
					d.editHost(h)
				}
				if labeledIconButton(c, iconTrash, L("删除")).Clicked() {
					d.confirmDeleteHost(h)
				}
			}
		case screenTerms:
			if h, ok := d.host(d.current); ok {
				if labeledIconButton(c, iconActivity, L("主机概况")).Clicked() {
					d.openHost(h.ID)
					d.sidePanel = sidePanelStats
					d.loadHostStats(h, true)
				}
			}
		case screenFlow:
			if labeledIconButton(c, iconCheck, L("保存")).Clicked() {
				d.saveFlowDraft(false)
			}
			if labeledIconButton(c, iconDownload, L("导出")).Clicked() {
				d.exportCurrentFlow()
			}
			if d.flowDraft.ID != "" {
				if primaryIconButton(c, iconPlay, L("创建任务")).Clicked() {
					d.newTaskForFlow(d.flowDraft.ID)
				}
				if iconButton(c, iconTrash, L("删除编排")).Clicked() {
					d.deleteFlow(d.flowDraft.ID)
				}
			}
		case screenTask:
			if d.taskRunning {
				stop := labeledIconButton(c, iconStop, ternary(d.taskStopping, L("停止中…"), L("停止")))
				stop.Disabled(d.taskStopping)
				if stop.Clicked() {
					d.stopTaskRun()
				}
			} else {
				if labeledIconButton(c, iconCheck, L("保存")).Clicked() {
					d.saveTaskDraft(false)
				}
				if primaryIconButton(c, iconPlay, L("运行任务")).Clicked() {
					d.startTaskRun()
				}
				if d.taskDraft.ID != "" {
					if iconButton(c, iconTrash, L("删除任务")).Clicked() {
						d.deleteTask(d.taskDraft.ID)
					}
				}
			}
		case screenBatch:
			if d.batchRunning {
				if ui.Button(c, L("停止")).OnClick(d.stopBatch).Clicked() {
				}
			} else if labeledIconButton(c, iconLayers, L("重新选择")).Clicked() {
				d.goOverview()
			}
		case screenLocal:
			if ls := d.currentLocalSession(); ls != nil {
				if h, ok := d.localBoundHost(ls); ok {
					if labeledIconButton(c, iconTransfer, L("SFTP")).Clicked() {
						d.sidePanel = sidePanelFiles
						d.resetFilePanelForHost(h.ID)
						if !d.tempTargetWaiting(h) && !d.filesLoaded {
							d.loadFiles(h.ID, d.filesDir)
						}
					}
					if labeledIconButton(c, iconActivity, L("概况")).Clicked() {
						d.sidePanel = sidePanelStats
						d.loadHostStats(h, true)
					}
				}
				if d.localSessionRunning(ls) {
					if labeledIconButton(c, iconRefresh, L("重启")).Clicked() {
						d.restartLocalSession(ls.ID)
					}
				} else if primaryIconButton(c, iconPlay, L("启动")).Clicked() {
					d.startLocalSession(ls)
				}
			} else if primaryIconButton(c, iconPlay, L("新建")).Clicked() {
				d.openLocalTerminal()
			}
		}
	})
}

func (d *desk) goOverview() {
	d.rememberLastTerminal()
	d.section = "hosts"
	d.screen = screenOverview
	d.trimTerminalFrameCaches()
}

// rememberLastTerminal records the terminal tab being left so the app logo can
// bring the user straight back from the overview or settings. Non-terminal
// tabs such as settings are intentionally ignored.
func (d *desk) rememberLastTerminal() {
	i := d.tabIndex(d.activeTabID())
	if i < 0 {
		return
	}
	t := d.tabs[i]
	if (t.Kind == "host" || t.Kind == "local") && !t.Detached {
		d.lastTermTab = t.ID
	}
}

func (d *desk) lastTerminalTab() (workTab, bool) {
	if d.lastTermTab != "" {
		if i := d.tabIndex(d.lastTermTab); i >= 0 {
			t := d.tabs[i]
			if (t.Kind == "host" || t.Kind == "local") && !t.Detached {
				return t, true
			}
		}
	}
	for i := len(d.tabs) - 1; i >= 0; i-- {
		if t := d.tabs[i]; (t.Kind == "host" || t.Kind == "local") && !t.Detached {
			return t, true
		}
	}
	return workTab{}, false
}

func (d *desk) restoreLastTerminal() bool {
	t, ok := d.lastTerminalTab()
	if !ok {
		return false
	}
	d.activateTab(t)
	return true
}

// homeAction is a two-way home control: from the overview it returns to the
// last terminal tab; from that tab it goes back to the overview. From other
// pages (settings, tasks, flows) it jumps straight to the last terminal.
func (d *desk) homeAction() {
	t, ok := d.lastTerminalTab()
	if !ok {
		d.goOverview()
		return
	}
	if d.screen != screenOverview && d.activeTabID() == t.ID {
		d.goOverview()
		return
	}
	d.activateTab(t)
}

func (d *desk) homeTooltip() string {
	t, ok := d.lastTerminalTab()
	if !ok || (d.screen != screenOverview && d.activeTabID() == t.ID) {
		return L("返回总览")
	}
	return L("返回当前终端")
}

func (d *desk) fileConnKeyFor(session, hostID string) string {
	if tab := d.hostTabForSession(session); tab != nil && tab.HostID == hostID {
		return sessionConnKey(hostID, session)
	}
	return hostID
}

func (d *desk) resetFilePanelForHost(id string) {
	d.resetFilePanelForSession(d.sessionForHost(id), id)
}

func (d *desk) resetFilePanelForSession(session, id string) {
	if session == "" {
		session = id
	}
	if d.filesHost == id && d.filesSession == session {
		return
	}
	d.stashFilePanel()
	d.filesHost = id
	d.filesSession = session
	d.filesKey = d.fileConnKeyFor(session, id)
	d.filesLoaded = false
	d.filesLoading = false
	d.filesSeq++
	d.files = nil
	d.filesErr = ""
	d.fileAt = -1
	d.filesDir = ""
	d.filesHome = ""
	d.filesParent = ""
	d.fileTable = ui.ListState{}
	if saved, ok := d.filePanels[session]; ok {
		d.filesLoaded = saved.Loaded
		d.filesDir = saved.Dir
		d.filesHome = saved.Home
		d.filesParent = saved.Parent
		d.files = saved.Files
		d.filesErr = saved.Err
		d.fileAt = saved.At
		d.fileTable = saved.Table
	}
}

func (d *desk) openHost(id string) {
	d.invalidateTerminalFrames()
	defer d.trimTerminalFrameCaches()
	d.section = "hosts"
	// If this host's only terminal lives in a detached window, bring that
	// window forward rather than silently opening a second shell for the same
	// host in the main window.
	if d.firstHostTab(id) == nil && d.focusDetachedHost(id) {
		return
	}
	d.screen = screenHost
	d.termFocus = "host"
	d.current = id
	d.ensureHostTab(id)
	if tab := d.hostTabForSession(d.currentSession); tab == nil || tab.HostID != id {
		if first := d.firstHostTab(id); first != nil {
			d.currentSession = tabSession(*first)
		}
	}
	if tab := d.currentHostTab(); tab != nil {
		d.switchSidePanelTo(tab.ID)
	} else {
		d.switchSidePanelTo("host:" + id)
	}
	if h, ok := d.host(id); ok {
		if hostproto.IsAgent(h.Protocol) || !hostproto.IsSSH(h.Protocol) {
			d.closeSidePanel()
		}
	}
	if h, ok := d.host(id); ok && hostproto.IsFTP(h.Protocol) {
		d.screen = screenHost
	}
	if tab := d.currentHostTab(); tab != nil {
		d.lastTermTab = tab.ID
	} else {
		d.lastTermTab = "host:" + id
	}
	d.resetFilePanelForHost(id)
	delete(d.connInfo, id)
	if ts := d.terms[d.currentSession]; ts != nil {
		ts.wantFocus = true
		if ts.connInfo.Ok {
			d.connInfo[id] = ts.connInfo
		}
	}
	if d.sidePanel == "files" && !d.filesLoaded {
		d.loadFiles(id, d.filesDir)
	}
}

func (d *desk) overviewView(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).Padding(22).Gap(16).Children(func() {
		// Hero
		hero := ui.Column(c).Padding(26).Gap(14).Radius(18).
			LinearGradient(ui.LinearGradient{Angle: 125, From: t.Accent.Alpha(0.14), To: t.Surface}).
			Border(1, t.Accent.Alpha(0.22)).Children(func() {
			ui.Text(c, L("编排写内容，任务选主机")).FontSize(24).Bold()
			ui.Text(c, L("编排包保存脚本、输入文件和结果路径；任务选择编排包与主机，保存后可反复运行。日志按任务名称和 ID 生成。")).
				FontSize(13).TextColor(t.TextMuted).MaxLines(3)
			ui.Row(c).Gap(8).Children(func() {
				if primaryIconButton(c, iconLayers, L("新建编排包")).Clicked() {
					d.newFlow()
				}
				if labeledIconButton(c, iconPlay, L("任务中心")).Clicked() {
					d.openTasks()
				}
				if labeledIconButton(c, iconTerminal, L("本地终端")).Clicked() {
					d.openLocalTerminal()
				}
			})
		})
		_ = hero

		ui.Row(c).Gap(12).Children(func() {
			d.statCard(c, L("主机"), fmt.Sprintf("%d", len(d.hosts)), L("已纳管"))
			d.statCard(c, L("已连接"), fmt.Sprintf("%d", d.connectedCount()), L("当前会话"))
			d.statCard(c, L("任务"), fmt.Sprintf("%d", len(d.tasks)), L("可重复运行"))
			if d.settings.LogEnabled {
				d.statCard(c, L("执行日志"), L("已开启"), L("设置中管理"))
			} else {
				d.statCard(c, L("执行日志"), L("已关闭"), L("设置中可开启"))
			}
		})

		// Hosts
		card(c, func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				sectionTitle(c, L("主机"), fmt.Sprintf(L("%d 台主机，按分组与名称排序"), len(d.hosts)))
				ui.Row(c).Grow(1)
				if len(d.hosts) > 0 {
					if ui.Button(c, L("全选")).Clicked() {
						for _, h := range d.filteredHosts() {
							d.selection.Add(h.ID)
						}
						d.multiSelecting = d.selection.Len() > 0
					}
					if ui.Button(c, L("清空")).Clicked() {
						d.clearHostSelection()
					}
				}
			})
			if len(d.hosts) == 0 {
				d.emptyHosts(c)
				return
			}
			d.overviewHostsTable(c)
		})

		ui.Row(c).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Children(func() {
				card(c, func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Row(c).Size(34, 34).Radius(9).Background(t.Accent.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Icon(c, iconSettings).Size(19, 19).TextColor(t.Accent)
						})
						ui.Column(c).Gap(2).Grow(1).Children(func() {
							ui.Text(c, L("运行设置")).FontSize(14).Bold()
							ui.Text(c, L("日志、SSH 配置同步与凭据库")).FontSize(11).TextColor(t.TextMuted)
						})
					})
					ui.Text(c, d.settingsSummary()).FontSize(12).TextColor(t.TextMuted)
					ui.Text(c, d.settingsTerminalSummary()).FontSize(12).TextColor(t.TextMuted).SingleLine()
					ui.Text(c, d.settingsSSHSummary()).FontSize(12).TextColor(t.TextMuted).SingleLine()
					ui.Row(c).Children(func() {
						if ui.Button(c, L("打开设置")).Clicked() {
							d.openSettings()
						}
					})
				})
			})
			ui.Column(c).Grow(1).Children(func() {
				card(c, func() {
					ui.Text(c, L("编排与任务")).FontSize(14).Bold()
					d.flowRow(c, "1", L("编排包"), L("脚本、输入文件、结果路径；可导出给别人"))
					d.flowRow(c, "2", L("任务"), L("选择编排包，再按分组或单机选择主机"))
					d.flowRow(c, "3", L("运行"), L("保存后可重复执行，日志按任务名称和 ID 生成"))
				})
			})
		})
	})
}

func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func (d *desk) connectedCount() int {
	n := 0
	for _, h := range d.hosts {
		if d.status[h.ID] == "connected" {
			n++
		}
	}
	return n
}

func (d *desk) statCard(c *ui.Context, label, value, hint string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Padding(16).Gap(4).Radius(14).Background(t.Surface).
		Border(1, t.Border).Shadow(0, 4, 14, 0, ui.RGBA(24, 21, 30, 0.05)).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, value).FontSize(19).Bold().SingleLine()
		ui.Text(c, hint).FontSize(10).TextColor(t.TextMuted)
	})
}

func (d *desk) flowRow(c *ui.Context, n, title, desc string) {
	t := c.Theme()
	ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Size(22, 22).Radius(11).Background(t.Accent.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, n).FontSize(11).Bold().TextColor(t.Accent)
		})
		ui.Column(c).Gap(1).Grow(1).Children(func() {
			ui.Text(c, title).FontSize(12).Bold()
			ui.Text(c, desc).FontSize(10).TextColor(t.TextMuted).SingleLine()
		})
	})
}

func (d *desk) overviewHostsTable(c *ui.Context) {
	t := c.Theme()
	hosts := d.hosts
	if d.overviewAt >= len(hosts) || d.overviewAt < 0 {
		d.overviewAt = -1
	}
	d.hostTable.RoundRows = true
	d.hostTable.RowHeight = 44
	d.hostTable.Key = func(i int) any { return hosts[i].ID }
	d.hostTable.Selected = &d.overviewAt
	// Keep the chosen host in the accent when the table loses focus, as it
	// did before MyGo 0.11 made an unfocused Table paint its choice gray.
	d.hostTable.KeepAccent = true
	cols := []ui.TableColumn{
		{Title: L("主机")},
		{Title: L("分组"), Width: 100},
		{Title: L("认证"), Width: 104},
		{Title: L("状态"), Width: 100},
		{Title: L("主机密钥"), Width: 200},
		{Title: L("操作"), Width: 110},
	}
	if w, _ := c.Size(); w < 1250 {
		cols = []ui.TableColumn{
			{Title: L("主机")},
			{Title: L("分组"), Width: 86},
			{Title: L("认证"), Width: 88},
			{Title: L("状态"), Width: 88},
			{Title: L("主机密钥"), Width: 128},
			{Title: L("操作"), Width: 96},
		}
	}
	table := ui.Table(c, &d.hostTable, cols, len(hosts), func(row, col int) {
		h := hosts[row]
		st := d.status[h.ID]
		chosen := d.hostTable.CellSelected(row, col)
		textColor, mutedColor := t.Text, t.TextMuted
		if chosen {
			textColor, mutedColor = t.AccentText, t.AccentText.Alpha(0.82)
		}
		cell := ui.Box(c).FillWidth().FillHeight().Children(func() {
			switch col {
			case 0:
				ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(5, 5).Children(func() {
					hostProtocolTile(c, hostproto.ProtocolOf(h), st, false)
					ui.Column(c).Gap(1).Children(func() {
						ui.Text(c, h.Name).FontSize(12).Bold().TextColor(textColor).SingleLine()
						ui.Text(c, hostTileDetail(h)).FontSize(10).TextColor(mutedColor).SingleLine().
							Tooltip(hostProtocolLine(h))
					})
				})
			case 1:
				ui.Text(c, valueOr(h.Group, "—")).FontSize(11).TextColor(mutedColor).SingleLine()
			case 2:
				if chosen {
					ui.Text(c, authShort(h)).FontSize(11).TextColor(t.AccentText)
				} else {
					ui.Row(c).Padding(2, 0).Children(func() {
						pill(c, authShort(h), t.Accent)
					})
				}
			case 3:
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					hostPresenceDot(c, st)
					color := hostPresenceColor(c, st)
					if chosen {
						color = t.AccentText
					}
					ui.Text(c, statusText(st)).FontSize(11).TextColor(color)
				})
			case 4:
				fp := "—"
				if hostproto.ProtocolOf(h) == ProtocolSSH {
					fp = shortFingerprint(h.Fingerprint)
				}
				ui.Text(c, fp).Font("monospace").FontSize(10).TextColor(mutedColor).SingleLine()
			case 5:
				ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
					openLabel := L("连接")
					if hostproto.IsFTP(h.Protocol) {
						openLabel = L("打开")
					}
					if ui.Button(c, openLabel).Clicked() {
						d.openHostPrimary(h)
					}
					deleteIcon, deleteLabel := iconTrash, L("删除主机")
					if hostproto.IsAgent(h.Protocol) {
						deleteIcon, deleteLabel = iconEyeOff, L("隐藏 Agent")
					}
					if iconButton(c, deleteIcon, deleteLabel).Clicked() {
						d.confirmDeleteHosts([]string{h.ID})
					}
				})
			}
		})
		if cell.RowDoubleClicked() {
			d.openHostDoubleClick(h)
		}
	})
	tableHeight := float32(36 + d.hostTable.RowHeight*float32(len(hosts)))
	if tableHeight < 150 {
		tableHeight = 150
	}
	if tableHeight > 250 {
		tableHeight = 250
	}
	table.Height(tableHeight)
	if table.Submitted() && d.overviewAt >= 0 && d.overviewAt < len(hosts) {
		d.openHostPrimary(hosts[d.overviewAt])
	}
}

func statusText(st string) string {
	switch st {
	case "connected":
		return L("已连接")
	case "online":
		return L("在线")
	case "offline":
		return L("离线")
	case "waiting":
		return L("等待上报")
	case "connecting":
		return L("连接中")
	case "error":
		return L("失败")
	default:
		return L("未连接")
	}
}

func (d *desk) emptyHosts(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Padding(28, 32).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Size(44, 44).Radius(22).Background(t.Accent.Alpha(0.1)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, iconServer).Size(22, 22).TextColor(t.Accent)
		})
		ui.Text(c, L("还没有主机")).FontSize(15).Bold()
		ui.Text(c, L("先添加一台服务器，再选择凭据或填写密码/私钥，即可自动登录。")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Children(func() {
			if primaryIconButton(c, iconPlus, L("添加第一台主机")).Clicked() {
				d.openNewHost()
			}
			if labeledIconButton(c, iconSettings, L("设置同步")).Clicked() {
				d.openSettings()
			}
		})
	})
}
