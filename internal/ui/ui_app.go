package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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
	minRightPanelWidth float32 = 300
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
	ID                  string
	Name                string
	Group               string
	Protocol            string
	AgentID             string
	Address             string
	Port                string
	SerialPort          string
	SerialBaud          string
	SerialDataBits      string
	SerialStopBits      string
	SerialParity        string
	SerialFlow          string
	Username            string
	CredentialID        string
	AuthMode            string
	KeyPath             string
	CertificatePath     string
	ProxyJump           string
	ProxyCommand        string
	ProxyCommandEnabled bool
	ProxyType           string
	ProxyAddress        string
	ProxyPort           string
	ProxyUsername       string
	ProxyPassword       string
	HasProxyPassword    bool
	ShowProxyPassword   bool
	ClearProxyPassword  bool
	FTPS                bool
	KeepAliveInterval   string
	KeepAliveCountMax   string
	LoginBlockID        string
	Password            string
	Passphrase          string
	RootPassword        string
	ClearPassword       bool
	ClearPassphrase     bool
	ClearRootPassword   bool
	ShowPassword        bool
	ShowRootPassword    bool
	Err                 string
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
	FromEditor    bool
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
	shuttingDown   atomic.Bool

	hosts          []HostSummary
	selection      idSet
	multiSelecting bool

	status         map[string]string
	connInfo       map[string]ConnectResult
	screen         string
	current        string
	currentSession string
	search         string

	section            string
	sidePanel          string
	sidePanelTab       string
	sidePanelByTab     map[string]string
	sidePanelWidth     float32
	ver                *ui.Signal[int]
	themeKey           string
	modalSignals       map[*bool]modalBinding
	modalSlots         map[*bool]*modalSlot
	modalVers          map[*bool]*ui.Signal[int]
	alertSlots         map[*bool]*alertSlot
	modalSeq           int
	dialogSyncPosted   bool
	navVer             *ui.Signal[int]
	navListVer         *ui.Signal[int]
	headerVer          *ui.Signal[int]
	pageVer            *ui.Signal[int]
	sidePanelVer       *ui.Signal[int]
	taskRunVer         *ui.Signal[int]
	batchRunVer        *ui.Signal[int]
	searchVer          *ui.Signal[int]
	modalBodyVer       *ui.Signal[int]
	taskRunTimer       *time.Timer
	batchRunTimer      *time.Timer
	directDialogs      bool
	minWindowW         int
	minWindowH         int
	windowLimitsQueued bool
	hostStats          map[string]*hostStatsState
	sidebarList        listState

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
	flowList         listState
	flowScroll       scrollPos
	flowRightScroll  scrollPos

	tasks           []TaskConfig
	currentTask     string
	taskDraft       TaskConfig
	taskSearch      string
	taskList        listState
	taskScroll      scrollPos
	taskRightScroll scrollPos

	hostTable   listState
	overviewAt  int
	serialPorts []string
	hostDrag    hostDragState
	hostDragVer *ui.Signal[int]
	hostRects   map[string]ui.Rect
	groupRects  map[string]ui.Rect

	termFocus          string
	terms              map[string]*termState
	tabs               []workTab
	tabDrag            tabDragState
	tabDragVer         *ui.Signal[int]
	tabRects           map[string]ui.Rect
	lastTermTab        string
	termViewMode       string
	commandText        string
	commandTarget      string
	blockRunBusy       atomic.Bool
	dockHeight         float32
	dockHeightSig      *ui.Signal[float32]
	dockDragY          float32
	dockDragStartH     float32
	rootEl             ui.Element
	pointerHeld        bool
	textSignals        map[*string]*textBinding
	focusAfterLayout   bool
	dirty              bool
	scrollStates       map[string]*ui.ScrollState
	tipHold            bool
	bumpPending        bool
	lastPressID        string
	lastPressAt        time.Time
	hostClickBefore    hostClickRollback
	skipHostClick      string
	bottomPanel        string
	commandsModal      bool
	commandForm        commandForm
	commandEditor      *ui.TextAreaElement
	commandResetCaret  bool
	commandRanges      *ui.Signal[[]ui.TextRange]
	commandStatus      *ui.Signal[string]
	commandStatusColor *ui.Signal[s.Color]
	commandBadState    bool
	commandBadSig      *ui.Signal[bool]
	blockInsert        *ui.Signal[bool]
	selectOpens        map[string]*ui.Signal[bool]
	blockSecretPicker  bool
	blockSecretQuery   string
	blockSecretListVer *ui.Signal[int]
	commandSelStart    int
	commandSelEnd      int
	commandsErr        string
	secretModal        bool
	secretForm         secretForm
	expandedGroups     map[string]bool
	hostExec           map[string]*hostExecState
	groupPick          string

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
	filesPath        string
	filesHome        string
	filesParent      string
	dirCache         map[string]directoryCacheEntry
	files            []FileEntry
	filesErr         string
	filesLoading     bool
	filesLoaded      bool
	filesSeq         int
	fileTable        listState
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

	hostModal   bool
	hostForm    hostForm
	hostFormSeq uint64

	credentials []CredentialView
	credErr     string
	credModal   bool
	credForm    credentialForm
	credFormSeq uint64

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
	authRemember   bool
	authErr        string
	authShowSig    *ui.Signal[bool]
	authReadySig   *ui.Signal[bool]
	authBusySig    *ui.Signal[bool]

	batchTab       int
	batchKind      string
	batchRunning   bool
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
	batchList      listState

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
	uiMu         sync.Mutex
	uiBuildDepth int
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
	d.settings = app.Store.Settings()
	SetLanguage(d.settings.Language)
	d.termViewMode = normalizeTerminalView(d.settings.TerminalView)
	d.reloadHosts()
	d.reloadFlows()
	d.reloadTasks()
	d.reloadCredentials()
	d.uploadDir = "."
	d.restoreTransferQueue()
	app.Agents.SetNotify(func(ev agentproto.AgentEvent) {
		d.update(func() {
			if ev.Kind == "host" || ev.NewHost {
				d.reloadHosts()
			} else {
				d.syncAgentStatuses()
			}
		})
	})
	app.Agents.Start()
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
	d.app.Hub.SetHostKeyPrompt(d.promptHostKey)
	group := strings.TrimSpace(d.settings.SSHConfigGroup)
	if group == "" {
		group = "ssh_config"
		d.settings.SSHConfigGroup = group
		_ = d.app.Store.SetSettings(d.settings)
	}
	_ = d.app.Store.AddGroup(group)
	path := d.settings.SSHConfigPath
	if strings.TrimSpace(path) == "" {
		path = defaultSSHConfigPath()
	}
	if _, err := NewHosts(d.app).SyncSSHConfig(path, group); err == nil {
		d.reloadHosts()
	}
	return d, nil
}
func (d *desk) reloadHosts() {
	hosts := NewHosts(d.app).List()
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
			if st := d.app.Hub.Status(h.ID); st.Connected {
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
	if d.app != nil && d.app.Store != nil && d.app.Store.IsTempHost(id) {
		if hc, err := d.app.Store.Host(id); err == nil {
			return d.app.Summary(hc), true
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

// hostClickRollback remembers the sidebar selection from before a click, so
// the first click of a double click cannot disturb a batch selection that is
// still being used while its host opens in a terminal.
type hostClickRollback struct {
	id        string
	at        time.Time
	selection idSet
	multi     bool
}

func (d *desk) rememberSelectionBeforeClick(id string, now time.Time) {
	d.hostClickBefore = hostClickRollback{id: id, at: now, multi: d.multiSelecting}
	for hid := range d.selection.All() {
		d.hostClickBefore.selection.Add(hid)
	}
}

func (d *desk) restoreSelectionBeforeDoubleClick(id string, now time.Time) {
	r := d.hostClickBefore
	if r.id != id || now.Sub(r.at) > 800*time.Millisecond {
		return
	}
	d.selection = r.selection
	d.multiSelecting = r.multi
	d.hostClickBefore = hostClickRollback{}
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
	d.runOnUI(fn, true)
}

// updateFrame runs fn on the window's thread and lets the frame it asks for
// draw, without rebuilding the view: a terminal scroll or selection only
// changes pixels the terminal canvas draws itself.
func (d *desk) updateFrame(fn func()) {
	d.runOnUI(fn, false)
}

// updateOutput applies terminal or transfer output. A real window draws a
// frame without rebuilding the page; windowless tests keep the full rebuild
// they always had, because their frame loop is the test itself.
func (d *desk) updateOutput(fn func()) {
	if d.win != nil {
		d.runOnUI(fn, false)
		return
	}
	d.update(fn)
}

func (d *desk) runOnUI(fn func(), rebuild bool) {
	if d.shuttingDown.Load() {
		return
	}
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
			if rebuild {
				d.bumpView()
				d.refreshAuxWindows()
			}
		})
		return
	}
	d.uiMu.Lock()
	defer d.uiMu.Unlock()
	safe()
}

// syncDetachedTitles updates the native title of detached terminal windows
// without rebuilding their views: shells commonly rewrite the title at every
// prompt, and rebuilding an open editor for each of those would disturb it.
func (d *desk) syncDetachedTitles() {
	if d.shuttingDown.Load() {
		return
	}
	for id, dw := range d.detachedTabs {
		if dw == nil || dw.Win == nil || dw.Win.IsDestroyed() {
			continue
		}
		i := d.tabIndex(id)
		if i < 0 || !d.tabs[i].Detached {
			continue
		}
		title := "Fletra — " + d.tabDisplayTitle(d.tabs[i])
		if title == dw.Title {
			continue
		}
		dw.Title = title
		dw.Win.SetTitle(title)
	}
}

// refreshDetachedWindows rebuilds detached terminal views, for the rare case
// where a toast must appear inside one of them. The editor window is left
// alone.
func (d *desk) refreshDetachedWindows() {
	if d.shuttingDown.Load() {
		return
	}
	for _, dw := range d.detachedTabs {
		if dw == nil || dw.Win == nil || dw.Win.IsDestroyed() || dw.Ver == nil {
			continue
		}
		w, ver := dw.Win, dw.Ver
		func() {
			defer d.recoverCrash("window.detached.refresh")
			w.Update(func() { ver.Set(ver.Get() + 1) })
		}()
	}
}

// refreshAuxWindows rebuilds detached terminal windows after state they draw
// changed. The editor window owns its own version signal: rebuilding its
// MyGo editor on every main-window or terminal update remounted the editor
// beneath the keyboard and dropped focus while the user typed.
func (d *desk) refreshAuxWindows() {
	if d.shuttingDown.Load() {
		return
	}
	bump := func(w *mygo.Window, ver *ui.Signal[int], where string) {
		if w == nil || w.IsDestroyed() || ver == nil {
			return
		}
		// A window can be closed between the check and the native call, and
		// a stale surface must never take the whole app down with it.
		defer d.recoverCrash(where)
		w.Update(func() {
			ver.Set(ver.Get() + 1)
		})
	}
	for _, dw := range d.detachedTabs {
		if dw != nil {
			bump(dw.Win, dw.Ver, "window.detached.refresh")
		}
	}
}

// invalidateEditor refreshes the editor's own window after its model changed
// (a tab opened, a file loaded or saved, a confirmation opened). It deliberately
// does not run for unrelated main-window state: that rebuilt the native editor
// while typing. The in-app fallback paints inside the main window instead.
func (d *desk) invalidateEditor() {
	if d == nil || d.shuttingDown.Load() {
		return
	}
	w := d.editor
	if w == nil {
		return
	}
	if w.Win != nil && !w.Win.IsDestroyed() && w.Ver != nil {
		win, ver := w.Win, w.Ver
		defer d.recoverCrash("window.editor.refresh")
		win.Update(func() {
			ver.Set(ver.Get() + 1)
		})
		return
	}
	if d.win != nil && !d.win.IsDestroyed() {
		d.bumpView()
	}
}

// invalidate asks for one frame after state changed outside an input event,
// such as a native window close. UI input already rebuilds the view.
func (d *desk) invalidate() {
	if d.shuttingDown.Load() {
		return
	}
	if d.win != nil && !d.win.IsDestroyed() {
		d.bumpView()
	}
	d.refreshAuxWindows()
}

// bumpNavKeepingCaret refreshes the sidebar without dropping the caret of a
// focused search field. Background transfer and batch updates use it too.
func (d *desk) bumpNavKeepingCaret() {
	d.ensureViewSignals()
	d.syncTextSignals()
	if d.pointerHeld {
		d.bumpPending = true
		return
	}
	d.bumpPending = false
	d.navVer.Set(d.navVer.Get() + 1)
}

// bumpNavList refreshes the sidebar's filtered list while leaving the search
// field itself in place. Rebuilding the whole sidebar on each keystroke
// replaced the focused input and dropped characters typed quickly.
func (d *desk) bumpNavList() {
	d.ensureViewSignals()
	if d.shuttingDown.Load() {
		return
	}
	d.syncTextSignals()
	d.navListVer.Set(d.navListVer.Get() + 1)
}

// bumpHeader refreshes only the page header (for example the live draft name
// while typing). The page below keeps its focused input alive.
func (d *desk) bumpHeader() {
	d.ensureViewSignals()
	if d.shuttingDown.Load() {
		return
	}
	d.syncTextSignals()
	d.headerVer.Set(d.headerVer.Get() + 1)
}

// invalidatePage refreshes the page below the header without rebuilding the
// sidebar or the tab strip. Settings controls use it: they change the page
// they live on and nothing to its left.
func (d *desk) invalidatePage() {
	if d.shuttingDown.Load() {
		return
	}
	if d.win != nil && !d.win.IsDestroyed() {
		d.bumpPage()
	}
	d.refreshAuxWindows()
}

func (d *desk) bumpPage() {
	d.ensureViewSignals()
	d.syncTextSignals()
	if d.pointerHeld {
		d.bumpPending = true
		return
	}
	d.pageVer.Set(d.pageVer.Get() + 1)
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
	if d == nil || d.shuttingDown.Load() {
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
	if d.shuttingDown.Load() {
		return
	}
	d.repaintTerminalSurfaces()
	d.scheduleTerminalRepaintBurst()
}

// repaintTerminalSurfaces drops every terminal's cached row bitmaps and asks
// each existing window to draw. Auxiliary windows are invalidated, not rebuilt:
// a focus or activation event must never remount the editor or detached
// terminal beneath the keyboard.
func (d *desk) repaintTerminalSurfaces() {
	if d == nil || d.shuttingDown.Load() {
		return
	}
	d.invalidateTerminalFrames()
	if d.win != nil && !d.win.IsDestroyed() {
		d.bumpView()
	}
	if w := d.editor; w != nil && w.Win != nil && !w.Win.IsDestroyed() {
		func() {
			defer d.recoverCrash("window.editor.repaint")
			w.Win.Invalidate()
		}()
	}
	for _, dw := range d.detachedTabs {
		if dw == nil || dw.Win == nil || dw.Win.IsDestroyed() {
			continue
		}
		func() {
			defer d.recoverCrash("window.detached.repaint")
			dw.Win.Invalidate()
		}()
	}
}

// scheduleTerminalRepaintBurst queues two post-activation repaints. The delay
// is deliberately small: it must land after AppKit has ordered the window in
// and drawn its first visible frame, but before the user notices stale glyphs.
func (d *desk) scheduleTerminalRepaintBurst() {
	for _, delay := range []time.Duration{120 * time.Millisecond, 480 * time.Millisecond} {
		time.AfterFunc(delay, func() {
			d.runOnUI(func() {
				if d == nil || d.shuttingDown.Load() {
					return
				}
				d.repaintTerminalSurfaces()
			}, false)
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

func (d *desk) showPendingToast() {
	c := ui.Current()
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
func (d *desk) appShortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { d.openNewHost() })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyN, func() { d.newFlow() })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyT, func() { d.newTask() })
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if ed := d.activeEditor(); ed != nil {
			d.saveFileEditor(ed)
			return
		}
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
			d.refreshFiles(d.current, d.filesDir)
			return
		}
		ts := d.terms[d.sessionForHost(d.current)]
		live := d.screen == screenHost && ts != nil && ts.shellWriter() != nil
		if live {
			switch d.sidePanel {
			case sidePanelFiles:
				d.refreshFiles(d.current, d.filesDir)
				return
			case sidePanelStats:
				d.loadHostStats(h, true)
				return
			}
		}
		d.reconnectHost(d.current)
	}
	ui.Shortcut(ui.Cmd, ui.KeyR, reconnectShortcut)
	if ui.Ctrl != ui.Cmd {
		// On macOS Cmd+R is the app shortcut. Also accept the literal Ctrl+R
		// asked for by keyboard users, but leave it to a focused live shell so
		// readline's reverse search still works.
		ui.Shortcut(ui.Ctrl, ui.KeyR, func() {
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
	if w == d.minWindowW && h == d.minWindowH {
		return
	}
	// MyGo grows an open window to a raised minimum itself, but calling it
	// from inside the frame callback is re-entrant on Windows: WM_SIZE can
	// rebuild the view while its element tree is still being created.
	// Apply the new floor after the current frame and coalesce bursts.
	if d.windowLimitsQueued {
		return
	}
	d.windowLimitsQueued = true
	d.win.Update(func() {
		d.windowLimitsQueued = false
		if d.win == nil || d.win.IsDestroyed() {
			return
		}
		nw, nh := d.windowMinimum()
		if nw == d.minWindowW && nh == d.minWindowH {
			return
		}
		d.minWindowW, d.minWindowH = nw, nh
		d.win.SetMinimumSize(nw, nh)
	})
}

// rootView builds the window shell once: the sidebar, the main area and the
// dialog host. Each region follows its own version, so a change rebuilds the
// region it belongs to instead of the whole tree.
func (d *desk) rootView() {
	d.ensureViewSignals()
	d.view()
}

// pressHoldsView reports whether a pointer press can start a click or drag
// that a view rebuild would cut short. Secondary presses and macOS's
// Ctrl+click open a native menu without a press target in the view; their
// release comes to the menu instead of the window, so deferring rebuilds for
// them leaves every later update waiting for another click.
func pressHoldsView(ev ui.InputEvent) bool {
	if ev.Button != 0 {
		return false
	}
	return runtime.GOOS != "darwin" || ev.Mods&ui.Ctrl == 0
}

// afterInput rebuilds the view once the input is handled, so a handler that
// changed the app's state is reflected by the next frame. Nothing is built
// again while a button is down: the element a press started on takes its
// moves and its release, and building the view again would take it away.
func (d *desk) afterInput(ev ui.InputEvent) {
	// Typing edits carry their own text: the field or the terminal already
	// has it, and rebuilding the view under the keys would take the focused
	// element away. The terminal consumes every key that reaches it, Enter
	// and Tab included. A field schedules a build for Enter, Escape, Tab and
	// shortcuts; one whose value the view reads live asks for a build itself,
	// in its OnChange.
	if d.terminalOwnsInput(ev) {
		return
	}
	if typingInput(ev) {
		if c := ui.Current(); c != nil && c.FocusTakesText() {
			return
		}
	}
	switch ev.Kind {
	case ui.InputCompose:
		d.scheduleView()
		return
	case ui.InputPointerDown:
		if pressHoldsView(ev) {
			d.pointerHeld = true
		}
		return
	case ui.InputPointerUp:
		d.pointerHeld = false
		if ev.Button == 1 && !ev.Canceled {
			// A right press opens a native context menu anchored to the
			// element under it. Rebuilding the view on the release would
			// remove that element and dismiss the menu at once. A cancel has
			// no menu left to keep, so it falls through and flushes work.
			return
		}
		// Let the element that owns a drag see the release first: rebuilding
		// here would take it away and leave the drag active forever.
		if d.tabDrag.active || d.hostDrag.active {
			d.scheduleView()
			return
		}
		// Rebuild after the event is dispatched, not during it: the element
		// that took the press still has to see the release and make its
		// click, and building the view again would take it away first. The
		// scrollbar also records where a drag left it in the frame after the
		// release; rebuilding before that frame would scroll back to the
		// offset the last frame showed.
		// The click handlers have run by now and the clicked control holds
		// the focus; a non-text control gives the keyboard back to the
		// terminal before the rebuild relocates what is focused. A text
		// field keeps it, and the native rebuild carries its focus and caret.
		d.keepTerminalKeyboardFocus()
		if c := ui.Current(); c != nil {
			c.Post(func() { d.bumpView() })
		} else {
			d.bumpView()
		}
		return
	case inputPointerMove:
		if d.pointerHeld {
			if d.hostDrag.active || d.tabDrag.active {
				d.rootEl.Repaint()
			}
			return
		}
	case ui.InputKeyUp:
		return
	}
	// A dialog footer writes only its caller's flag. Close the matching
	// layer in this same event: rebuilding may be deferred, and a dialog
	// that waits for the next input looks like a dead button.
	d.syncModalSignals()
	d.scheduleView()
}

// scheduleView builds the view again after the event being handled.
func (d *desk) scheduleView() {
	d.dirty = true
}

// doublePressed reports whether the press on id is the second of a double
// click. The platform counts the clicks of a press, but the view is built
// again after each input, which makes every press land on a new element and
// restarts that count: the time since the same row was last pressed is what
// tells a double click here.
func (d *desk) doublePressed(id string, now time.Time) bool {
	double := id != "" && d.lastPressID == id && now.Sub(d.lastPressAt) < 450*time.Millisecond
	d.lastPressID, d.lastPressAt = id, now
	return double
}

// bumpView rebuilds the view, on the main thread.
func (d *desk) bumpView() {
	// A dialog closed by a footer button or a background save leaves its
	// visibility signal up until the next build. Close it here, outside the
	// component body, where writing a signal is allowed.
	d.syncModalSignals()
	// A navigation or drawer change can raise or lower the minimum window
	// size. Sync after every rebuild, not only when the window first opens.
	d.syncWindowMinimum()
	d.ensureViewSignals()
	d.syncTextSignals()
	if d.pointerHeld {
		d.bumpPending = true
		return
	}
	d.bumpPending = false
	d.ver.Set(d.ver.Get() + 1)
	d.navVer.Set(d.navVer.Get() + 1)
	d.pageVer.Set(d.pageVer.Get() + 1)
}

// ensureViewSignals makes the versions of the two regions the window keeps:
// the sidebar and the main area. Each region's dynamic follows its own
// version, so a page change does not rebuild the sidebar and the window's
// root elements stay in place.
func (d *desk) ensureViewSignals() {
	if d.ver == nil {
		d.ver = ui.NewSignal(0)
	}
	if d.navVer == nil {
		d.navVer = ui.NewSignal(0)
	}
	if d.navListVer == nil {
		d.navListVer = ui.NewSignal(0)
	}
	if d.headerVer == nil {
		d.headerVer = ui.NewSignal(0)
	}
	if d.pageVer == nil {
		d.pageVer = ui.NewSignal(0)
	}
	if d.sidePanelVer == nil {
		d.sidePanelVer = ui.NewSignal(0)
	}
	if d.taskRunVer == nil {
		d.taskRunVer = ui.NewSignal(0)
	}
	if d.batchRunVer == nil {
		d.batchRunVer = ui.NewSignal(0)
	}
	if d.searchVer == nil {
		d.searchVer = ui.NewSignal(0)
	}
	if d.modalBodyVer == nil {
		d.modalBodyVer = ui.NewSignal(0)
	}
	if d.authShowSig == nil {
		d.authShowSig = ui.NewSignal(false)
	}
	if d.authReadySig == nil {
		d.authReadySig = ui.NewSignal(false)
	}
	if d.authBusySig == nil {
		d.authBusySig = ui.NewSignal(false)
	}
	if d.hostDragVer == nil {
		d.hostDragVer = ui.NewSignal(0)
	}
	if d.tabDragVer == nil {
		d.tabDragVer = ui.NewSignal(0)
	}
	if d.dockHeightSig == nil {
		h := d.dockHeight
		if h <= 0 {
			h = defaultDockHeight
		}
		d.dockHeightSig = ui.NewSignal(h)
	}
}

func (d *desk) bumpSearch() {
	d.ensureViewSignals()
	d.syncTextSignals()
	d.searchVer.Set(d.searchVer.Get() + 1)
}

func (d *desk) bumpModalBody() {
	d.ensureViewSignals()
	d.syncTextSignals()
	d.modalBodyVer.Set(d.modalBodyVer.Get() + 1)
}

// invalidateModalBody rebuilds the contents of the open dialogs without
// replacing their frames: typing in a dialog field updates its validation
// and preview, but does not rebuild the page or take the layer down.
func (d *desk) invalidateModalBody() {
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() { d.bumpModalBody() }, false)
		return
	}
	d.invalidate()
}

func (d *desk) bumpSidePanel() {
	d.ensureViewSignals()
	d.syncTextSignals()
	d.sidePanelVer.Set(d.sidePanelVer.Get() + 1)
}

// updateSidePanel applies file, stat and transfer events to the SFTP/stats
// drawer. A real window redraws that pane alone; windowless tests rebuild the
// page as before, because they have no frame loop to schedule a frame.
func (d *desk) updateSidePanel(fn func()) {
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() {
			fn()
			d.bumpSidePanel()
		}, false)
		return
	}
	d.update(fn)
}

// updateTransferPane applies a queue change. The transfer list lives in the
// drawer and the host subtitle in the sidebar, so neither enqueueing nor
// finishing a transfer needs to replace the page.
func (d *desk) updateTransferPane(fn func()) {
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() {
			fn()
			d.bumpSidePanel()
			d.bumpNavKeepingCaret()
		}, false)
		return
	}
	d.update(fn)
}

func (d *desk) bumpBatchRun() {
	d.syncTextSignals()
	if d.batchRunVer == nil {
		d.batchRunVer = ui.NewSignal(0)
	}
	d.batchRunVer.Set(d.batchRunVer.Get() + 1)
}

// runRefreshInterval bounds how often task and batch cards rebuild while
// output streams in. The model is updated per event; only the paint is
// coalesced, so logs stay responsive without rebuilding hundreds of rows for
// every line a command prints.
const runRefreshInterval = 80 * time.Millisecond

func (d *desk) scheduleBatchRunBump() {
	if d.batchRunTimer != nil {
		return
	}
	d.batchRunTimer = time.AfterFunc(runRefreshInterval, func() {
		d.runOnUI(func() {
			d.batchRunTimer = nil
			d.bumpBatchRun()
		}, false)
	})
}

// updateBatchRun applies one batch event and redraws the result card only.
func (d *desk) updateBatchRun(fn func()) {
	d.runOnUI(func() {
		fn()
		if d.win == nil {
			d.bumpBatchRun()
			return
		}
		d.scheduleBatchRunBump()
	}, false)
}

// updateBatchStatus is for events that also change a host's connection
// status, which the sidebar shows.
func (d *desk) updateBatchStatus(fn func()) {
	d.runOnUI(func() {
		fn()
		d.bumpBatchRun()
		d.bumpNavKeepingCaret()
	}, false)
}

func (d *desk) bumpTaskRun() {
	d.syncTextSignals()
	if d.taskRunVer == nil {
		d.taskRunVer = ui.NewSignal(0)
	}
	d.taskRunVer.Set(d.taskRunVer.Get() + 1)
}

func (d *desk) scheduleTaskRunBump() {
	if d.taskRunTimer != nil {
		return
	}
	d.taskRunTimer = time.AfterFunc(runRefreshInterval, func() {
		d.runOnUI(func() {
			d.taskRunTimer = nil
			d.bumpTaskRun()
		}, false)
	})
}

func (d *desk) updateTaskRun(fn func()) {
	d.runOnUI(func() {
		fn()
		if d.win == nil {
			d.bumpTaskRun()
			return
		}
		d.scheduleTaskRunBump()
	}, false)
}

func (d *desk) view() {
	if d.win == nil {
		d.uiMu.Lock()
		d.uiBuildDepth = 1
		defer func() {
			d.uiBuildDepth = 0
			d.uiMu.Unlock()
		}()
	}
	defer d.recoverCrash("view")
	d.viewContent()
}

// buildRegion runs the body of a dynamic region. A test build has no window
// to marshal background updates onto, so it shares uiMu with runOnUI: the
// frame reads the same state the background write is changing. A real window
// builds on its own UI thread and needs no lock.
func (d *desk) buildRegion(fn func()) {
	if d.win == nil && d.uiBuildDepth == 0 {
		d.uiMu.Lock()
		d.uiBuildDepth = 1
		defer func() {
			d.uiBuildDepth = 0
			d.uiMu.Unlock()
		}()
	}
	fn()
}

func (d *desk) viewContent() {
	d.ensureViewSignals()
	applyModernTheme(d.settings.Theme, &d.themeKey)
	d.syncWindowMinimum()
	d.showPendingToast()
	d.appShortcuts()
	root := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		ui.Dynamic(func() {
			d.buildRegion(func() {
				d.navVer.Get()
				d.sidebar()
			})
		})
		d.main()
	})
	root.OnKey(d.terminalTabFallback)
	d.rootEl = root
	ui.Overlay(func() {
		ui.Dynamic(func() {
			d.ensureViewSignals()
			d.hostDragVer.Get()
			d.tabDragVer.Get()
			d.hostDragOverlay()
			d.tabDragOverlay()
		})
	})
	// The content of both regions is made by hand: follow the version of
	// each region, and rebuild it from the frame after the input that
	// changed its state is handled. Rebuilding on every frame kept hover
	// and tooltips from ever settling; changes from outside input call
	// d.update/invalidate themselves.
	root.ObserveInput(func(ev ui.InputEvent) { d.afterInput(ev) })
	ui.OnFrame(func(ui.Frame) bool {
		d.showPendingToast()
		if d.focusAfterLayout {
			d.focusAfterLayout = false
		} else {
			d.keepTerminalKeyboardFocus()
		}
		d.syncDialogSlots()
		if d.tipHold {
			return true
		}
		if d.dirty {
			d.dirty = false
			d.bumpView()
		} else {
			d.rootEl.Repaint()
		}
		return true
	})
	// The forms register their dialogs here, following the main area: an
	// opening brings a new slot, and the host declares its layer.
	ui.Dynamic(func() {
		d.buildRegion(func() {
			d.ver.Get()
			d.declareModals()
		})
	})
	// A floating editor panel belongs to the main window's overlay.
	ui.Dynamic(func() {
		d.buildRegion(func() {
			d.ver.Get()
			d.fileEditorView()
		})
	})
	// Form dialogs live in their own layers, declared once per opening by
	// the host below: declaring them again on every build of the view
	// closed and reopened the layer on each keystroke, so a dialog field
	// could take one character before losing the focus. Their content
	// still follows the view through the dynamic inside the frame.
	d.renderModalHost()
}

// declareModals registers the content of every form dialog. The dialog
// host declares the layers from those slots; this function only updates
// what the host would draw.
func (d *desk) declareModals() {
	d.hostModalView()
	d.csvImportView()
	d.credentialModalView()
	d.commandsModalView()
	d.blockSecretPickerView()
	d.authModalView()
	d.hostKeyModalView()
	d.promptView()
	d.confirmView()
	d.pastePromptView()
	d.quitModalView()
}

func (d *desk) sidebar() {
	width := leftRailWidth
	if !d.leftCollapsed {
		width += leftSidebarWidth
	}
	ui.Row().Style(s.Width(width), s.Height(s.Fill), s.Background(s.Palette.Background), s.BorderColor(s.Palette.
		Border), s.BorderWidth(0, 1, 0, 0)).Children(func() {
		d.leftNav()
		if d.leftCollapsed {
			return
		}
		switch d.section {
		case "flows":
			d.flowSidebar()
			return
		case "tasks":
			d.taskSidebar()
			return
		}
		d.hostSidebar()
	})
}

func (d *desk) leftNav() {
	ui.Column().Style(s.Width(leftRailWidth), s.Height(s.Fill), s.Padding(4, 4), s.Gap(4)).Children(func() {
		home := ui.Row().Style(s.Width(28), s.Height(28), s.Radius(8), s.Background(s.Palette.Accent), s.Align(s.Center), s.Justify(s.Center)).
			Children(func() {
				ui.Icon(iconTerminal).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.AccentText))
			})
		home.Tooltip(d.homeTooltip())
		home.OnClick(func() {
			d.homeAction()
		})
		ui.Box().Style(s.Height(2))
		nav := func(icon *ui.SVG, label, section string) {
			active := d.section == section && d.screen != screenSettings
			btn := ui.Column().Style(s.Width(34), s.Height(36), s.Radius(8), s.Padding(2, 1), s.Align(s.Center), s.Justify(s.Center), s.Gap(1), s.BorderWidth(0), s.BorderColor(s.Palette.
				Border))
			if active {
				btn.Style(s.Background(s.Palette.Accent.Alpha(0.10)))
			}
			btn.Children(func() {
				ui.Icon(icon).Style(s.Width(13), s.Height(13), s.TextColor(ternary(active, s.Palette.Accent, s.Palette.TextMuted)))
				ui.Text(label).Style(s.FontSize(9), s.NoWrap(true), s.TextColor(ternary(active, s.Palette.Accent, s.Palette.TextMuted)))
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
			if !active {
				btn.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
			}
		}
		nav(iconServer, L("主机"), "hosts")
		nav(iconLayers, L("编排"), "flows")
		nav(iconPlay, L("任务"), "tasks")
		ui.Row().Style(s.Grow(1))
		btn := ui.Column().Style(s.Width(34), s.Height(34), s.Radius(8), s.Padding(2, 1), s.BorderWidth(0), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Justify(s.Center), s.Gap(1))
		btn.Children(func() {
			ui.Icon(iconSettings).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(L("设置")).Style(s.FontSize(9), s.NoWrap(true), s.TextColor(s.Palette.TextMuted))
		})
		btn.OnClick(func() { d.openSettings() })
		btn.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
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

func (d *desk) hostSidebar() {
	d.hostRects = map[string]ui.Rect{}
	d.groupRects = map[string]ui.Rect{}
	ui.Column().Style(s.Width(leftSidebarWidth), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Padding(12, 10, 8, 10), s.Gap(5), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
				ui.Text("Fletra").Style(s.FontSize(16), s.FontWeight(s.Bold))
				ui.Text(L("编排 · 终端 · 文件")).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted))
			})
			iconButtonSmall(iconChevronLeft, L("收起左侧列表")).OnClick(func() {
				d.leftCollapsed = true
			})
		})
		d.textField(&d.search).Placeholder(L("搜索名称、地址、分组")).Style(s.Height(32), s.Padding(0, 12, 4, 10)).Label(L("搜索主机")).OnChange(onBoundChange(func() {
			d.bumpNavList()
		}))

		groups := d.hostGroups()
		ui.Row().Style(s.Padding(12, 3), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(L("主机")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Textf(L("%d 台 · %d 组"), len(d.hosts), len(groups)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})

		ui.Dynamic(func() {
			d.buildRegion(func() {
				d.navListVer.Get()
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
				list := listView(d, "sidebar", &d.sidebarList, len(rows), func(i int) {
					d.sideRowView(rows[i])
				}).Style(s.Grow(1), s.Padding(0, 5, 0, 0))
				// Right-clicking the empty part of the list is a top-level action:
				// create a group, or create an ungrouped connection.
				list.ContextMenu(func(m *ui.Menu) {
					m.Item(L("新建分组")).Icon(groupMenuNew).OnClick(func() {
						d.promptNewGroup(nil)
					})
					m.Item(L("新建连接")).Icon(groupMenuNewHost).OnClick(func() {
						d.openNewHostInGroup("")
					})
				})
				if n := len(d.hosts); n > 0 {
					hint := L("单击选中 · 双击连接")
					if d.multiSelecting {
						hint = L("勾选复选框增减 · 右键连接或删除")
					}
					ui.Text(hint).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.MaxLines(2), s.Padding(12, 0, 12, 3))
				}
			})
		})

		divider()
		ui.Column().Style(s.Padding(10), s.Gap(6)).Children(func() {
			if d.multiSelecting {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Badge(fmt.Sprintf("%d", d.selection.Len())).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
					ui.Text(L("台主机已选择")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
					ui.Button(L("清空")).OnClick(func() {
						d.clearHostSelection()
					})
				})
				ui.Row().Style(s.Gap(6)).Children(func() {
					ui.Button(L("批量操作")).Style(s.Grow(1)).OnClick(func() {
						d.openBatch(0)
					})
					primaryIconButton(iconPlug, L("连接所选")).Style(s.Grow(1)).OnClick(func() {
						d.connectHosts(d.selectedIDs())
					})
				})
			}
			ui.Row().Style(s.Gap(7)).Children(func() {
				primaryIconButton(iconPlus, L("新建主机")).Style(s.Grow(1)).OnClick(func() {
					d.openNewHost()
				})
				labeledIconButton(iconPlay, L("任务")).OnClick(func() {
					d.openTasks()
				})
			})
		})
	})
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

func (d *desk) sideRowView(sr sideRow) {
	if sr.host != nil {
		d.hostRowAt(*sr.host, 20)
		return
	}
	d.groupRow(sr.group, sr.label)
}

func (d *desk) groupRow(group, name string) {
	total := len(d.hostsInGroup(group))
	chosen := d.groupSelectedCount(group)
	expanded := d.groupExpanded(group)
	nameColor := s.Palette.Text
	countColor := s.Palette.TextMuted
	rowStyle := []s.Attr{s.Padding(6, 7, 6, 7), s.Gap(5), s.Align(s.Center), s.Radius(9),
		s.Hover(s.Background(s.Palette.SurfaceHover))}
	degree := float32(0)
	if expanded {
		degree = 90
	}
	row := ui.Row().Style(rowStyle...).Children(func() {
		ui.Icon(iconChevron).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted), s.Rotate(degree))
		ui.Icon(iconFolder).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
		ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(nameColor), s.SingleLine(true), s.Grow(1))
		if d.multiSelecting && chosen > 0 {
			ui.Badge(fmt.Sprintf("%d/%d", chosen, total)).Style(s.Background(s.Palette.Accent.Alpha(0.1)), s.TextColor(s.Palette.Accent))
		} else {
			ui.Textf("%d", total).Style(s.FontSize(10), s.TextColor(countColor))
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
			sig := ui.NewSignal(state)
			ui.CheckboxState(sig, "").Label(L("选择本组") + " " + name).Disabled(total == 0).OnChange(func() {
				on := sig.Get() == ui.CheckOn
				d.update(func() {
					if on {
						d.expandedGroups[group] = true
					}
					d.setGroupSelection(group, on)
					d.normalizeSelectionMode()
				})
			})
		}
	})
	row = row.OnClick(func() {
		if multiSelectModifier(ui.Current().Modifiers()) {
			d.update(func() {
				d.multiSelecting = true
				if d.selection.Len() == 0 {
					d.expandedGroups[group] = true
				}
				d.setGroupSelection(group, !(total > 0 && chosen == total))
				d.normalizeSelectionMode()
			})
			return
		}
		d.update(func() { d.toggleGroup(group) })
	})
	row = row.Draw(func(_ *ui.Painter, r ui.Rect) {
		d.groupRects[group] = r
	})
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(L("新建连接")).Icon(groupMenuNewHost).OnClick(func() {
			d.openNewHostInGroup(group)
		})
		m.Item(L("新建分组")).Icon(groupMenuNew).OnClick(func() {
			d.promptNewGroup(nil)
		})
		m.Item(L("重命名分组")).Icon(groupMenuRename).Disabled(group == "").OnClick(func() {
			d.promptRenameGroup(group)
		})
		m.Item(L("删除分组")).Icon(groupMenuDelete).Danger().Disabled(group == "").OnClick(func() {
			d.removeGroupNow(group)
		})
		m.Separator()
		m.Item(L("导入主机到「") + name + "」").OnClick(func() {
			d.openCSVImportForGroup(group)
		})
		m.Item(L("新建任务并选中整组")).OnClick(func() {
			if len(d.hostsInGroup(group)) == 0 {
				d.toastErr(L("该分组没有主机"))
			} else {
				d.newTaskForGroup(group)
			}
		})
	})
}

func (d *desk) hostRowAt(h HostSummary, indent int) {
	chosen := d.selection.Has(h.ID)
	st := d.status[h.ID]
	cursor := s.CursorGrab
	if d.hostDrag.active && d.hostDrag.sourceID == h.ID {
		cursor = s.CursorGrabbing
	}

	rowStyle := []s.Attr{s.Padding(5, 7, 5, float32(8+indent)), s.Gap(7), s.Align(s.Center), s.Radius(9), s.Cursor(cursor)}
	if chosen {
		rowStyle = append(rowStyle, s.Background(s.Palette.Accent.Alpha(0.16)))
	} else {
		rowStyle = append(rowStyle, s.Hover(s.Background(s.Palette.SurfaceHover)))
	}

	row := ui.Row().Style(rowStyle...).Children(func() {
		hostProtocolTile(hostproto.ProtocolOf(h), st, true)
		ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
			ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
				ui.Text(h.Name).Style(s.FontSize(12), s.SingleLine(true), s.Grow(1)).Tooltip(L("拖动更换分组"))
				if h.HasKey {
					ui.Icon(iconKey).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted)).Tooltip(h.AuthLabel)
				}
				if h.HasPassword {
					ui.Icon(iconLock).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted)).Tooltip(h.AuthLabel)
				}
			})
			ui.Text(hostTileDetail(h)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).
				Tooltip(hostProtocolLine(h))
		})
		if d.multiSelecting {
			on := ui.NewSignal(chosen)
			ui.Checkbox(on, "").Label(L("选择 ") + h.Name).OnChange(func() {
				d.update(func() {
					if on.Get() {
						d.selection.Add(h.ID)
					} else {
						d.selection.Remove(h.ID)
					}
					d.normalizeSelectionMode()
				})
			})
		}
	})
	targets := []string{h.ID}
	multi := chosen && d.selection.Len() > 1
	if multi {
		targets = d.selectedIDs()
	}
	row = row.OnClick(func() {
		if d.skipHostClick == h.ID {
			d.skipHostClick = ""
			return
		}
		d.rememberSelectionBeforeClick(h.ID, ui.Current().Now())
		if multiSelectModifier(ui.Current().Modifiers()) {
			d.multiSelecting = true
			if d.selection.Has(h.ID) {
				d.selection.Remove(h.ID)
			} else {
				d.selection.Add(h.ID)
			}
			d.normalizeSelectionMode()
			return
		}
		d.selectSingleHost(h.ID)
	})
	row = row.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			now := ui.Current().Now()
			second := false
			if multiSelectModifier(ev.Mods) {
				d.lastPressID = ""
				d.lastPressAt = time.Time{}
			} else {
				second = d.doublePressed(h.ID, now)
				if ev.Clicks >= 2 {
					second = true
				}
			}
			if second {
				d.lastPressID = ""
				d.lastPressAt = time.Time{}
				if d.hostDrag.active {
					d.hostDrag = hostDragState{}
					d.notifyHostDrag()
				}
				d.skipHostClick = h.ID
				d.restoreSelectionBeforeDoubleClick(h.ID, now)
				d.update(func() { d.openHostDoubleClick(h) })
				return
			}
			d.skipHostClick = ""
			b := d.hostRects[h.ID]
			if b.W <= 0 {
				return
			}
			if d.multiSelecting && ev.X > b.W-28 {
				return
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
		case ui.PointerMove:
			if d.hostDrag.sourceID != h.ID || ev.Button != 0 {
				return
			}
			b, ok := d.hostRects[h.ID]
			if !ok {
				return
			}
			x, y := b.X+ev.X, b.Y+ev.Y
			d.hostDrag.pointerX, d.hostDrag.pointerY = x, y
			if !d.hostDrag.active {
				dx, dy := x-d.hostDrag.startX, y-d.hostDrag.startY
				if dx*dx+dy*dy < 36 {
					return
				}
				d.hostDrag.active = true
			}
			d.hostDrag.target, d.hostDrag.hasTarget = d.hostDropGroupAt(x, y)
			d.notifyHostDrag()
		case ui.PointerRelease, ui.PointerCancel:
			if d.hostDrag.sourceID != h.ID {
				return
			}
			active := d.hostDrag.active
			ids := append([]string(nil), d.hostDrag.ids...)
			x, y := d.hostDrag.pointerX, d.hostDrag.pointerY
			if b, ok := d.hostRects[h.ID]; ok {
				x, y = b.X+ev.X, b.Y+ev.Y
			}
			group, hasTarget := d.hostDropGroupAt(x, y)
			d.hostDrag = hostDragState{}
			if !active {
				return
			}
			d.notifyHostDrag()
			if ev.Kind == ui.PointerRelease && hasTarget {
				d.update(func() { d.moveHostsToGroup(ids, group) })
			}
			d.scheduleView()
		}
	})
	row = row.Draw(func(_ *ui.Painter, r ui.Rect) {
		d.hostRects[h.ID] = r
	})
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(L("连接")).OnClick(func() {
			d.connectHosts(targets)
		})
		// Editing applies to one host only, so a multi-selection leaves it out
		// instead of guessing which row the user meant.
		if len(targets) == 1 {
			m.Item(L("编辑主机")).OnClick(func() {
				d.editHost(h)
			})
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
		m.Item(deleteLabel).OnClick(func() {
			d.confirmDeleteHosts(targets)
		})
	})
}

func (d *desk) main() {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		ui.Dynamic(func() {
			d.buildRegion(func() {
				d.ver.Get()
				d.headerVer.Get()
				d.mainTop()
			})
		})
		ui.Dynamic(func() {
			d.buildRegion(func() {
				d.pageVer.Get()
				d.mainPage()
			})
		})
	})
}

// mainTop is the header and tab strip, the part above the page. It follows
// the main version; the page below has a version of its own, so a change
// that only affects one of them does not rebuild the other.
func (d *desk) mainTop() {
	switch d.screen {
	case screenFlow, screenTask, screenBatch:
		d.mainHeader()
	}
	switch d.screen {
	case screenHost, screenTerms, screenLocal, screenBatch, screenSettings:
		if d.hasMainTabs() {
			d.tabBar()
		}
	}
}

func (d *desk) mainPage() {
	switch d.screen {
	case screenHost:
		d.hostView()
	case screenTerms:
		d.termsView()
	case screenFlow:
		d.flowView()
	case screenTask:
		d.taskView()
	case screenBatch:
		d.batchView()
	case screenLocal:
		d.localView()
	case screenSettings:
		d.settingsView()
	default:
		d.overviewView()
	}
}

func (d *desk) mainHeader() {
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

	ui.Row().Style(s.Padding(14, 22), s.Gap(12), s.Align(s.Center), s.Background(s.Palette.Background), s.BorderColor(s.Palette.
		Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		if d.screen != screenOverview && d.screen != screenFlow && d.screen != screenTask {
			iconButton(iconArrowLeft, L("返回总览")).OnClick(func() {
				d.goOverview()
			})
		}
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(subtitle).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		if d.screen == screenTask {
			taskRunStateBadge(d, d.taskDraft)
		}

		if len(d.tabs) == 0 && d.screen != screenFlow && d.screen != screenTask {
			iconButton(iconTerminal, L("新建本地终端")).OnClick(func() {
				d.openLocalTerminal()
			})
		}

		switch d.screen {
		case screenOverview:
			labeledIconButton(iconSettings, L("设置")).OnClick(func() {
				d.openSettings()
			})
			primaryIconButton(iconPlus, L("新建主机")).OnClick(func() {
				d.openNewHost()
			})
		case screenHost:
			if h, ok := d.host(d.current); ok {
				labeledIconButton(iconEdit, L("编辑")).OnClick(func() {
					d.editHost(h)
				})
				labeledIconButton(iconTrash, L("删除")).OnClick(func() {
					d.confirmDeleteHost(h)
				})
			}
		case screenTerms:
			if h, ok := d.host(d.current); ok {
				labeledIconButton(iconActivity, L("主机概况")).OnClick(func() {
					d.openHost(h.ID)
					d.sidePanel = sidePanelStats
					d.loadHostStats(h, true)
				})
			}
		case screenFlow:
			labeledIconButton(iconCheck, L("保存")).OnClick(func() {
				d.saveFlowDraft(false)
			})
			labeledIconButton(iconDownload, L("导出")).OnClick(func() {
				d.exportCurrentFlow()
			})
			if d.flowDraft.ID != "" {
				primaryIconButton(iconPlay, L("创建任务")).OnClick(func() {
					d.newTaskForFlow(d.flowDraft.ID)
				})
				iconButton(iconTrash, L("删除编排")).OnClick(func() {
					d.deleteFlow(d.flowDraft.ID)
				})
			}
		case screenTask:
			if d.taskRunning {
				stop := labeledIconButton(iconStop, ternary(d.taskStopping, L("停止中…"), L("停止")))
				stop.Disabled(d.taskStopping)
				stop.OnClick(func() {
					d.stopTaskRun()
				})
			} else {
				labeledIconButton(iconCheck, L("保存")).OnClick(func() {
					d.saveTaskDraft(false)
				})
				primaryIconButton(iconPlay, L("运行任务")).OnClick(func() {
					d.startTaskRun()
				})
				if d.taskDraft.ID != "" {
					iconButton(iconTrash, L("删除任务")).OnClick(func() {
						d.deleteTask(d.taskDraft.ID)
					})
				}
			}
		case screenBatch:
			if d.batchRunning {
				ui.Button(L("停止")).OnClick(d.stopBatch).OnClick(func() {
				})
			} else {
				labeledIconButton(iconLayers, L("重新选择")).OnClick(func() {
					d.goOverview()
				})
			}
		case screenLocal:
			if ls := d.currentLocalSession(); ls != nil {
				if h, ok := d.localBoundHost(ls); ok {
					labeledIconButton(iconTransfer, L("SFTP")).OnClick(func() {
						d.sidePanel = sidePanelFiles
						d.resetFilePanelForHost(h.ID)
						if !d.tempTargetWaiting(h) && !d.filesLoaded {
							d.loadFiles(h.ID, d.filesDir)
						}
					})
					labeledIconButton(iconActivity, L("概况")).OnClick(func() {
						d.sidePanel = sidePanelStats
						d.loadHostStats(h, true)
					})
				}
				if d.localSessionRunning(ls) {
					labeledIconButton(iconRefresh, L("重启")).OnClick(func() {
						d.restartLocalSession(ls.ID)
					})
				} else {
					primaryIconButton(iconPlay, L("启动")).OnClick(func() {
						d.startLocalSession(ls)
					})
				}
			} else {
				primaryIconButton(iconPlay, L("新建")).OnClick(func() {
					d.openLocalTerminal()
				})
			}
		}
	})
}

func (d *desk) goOverview() {
	d.closeSelectPopups()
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
	d.filesPath = ""
	d.filesHome = ""
	d.filesParent = ""
	d.fileTable = listState{}
	if saved, ok := d.filePanels[session]; ok {
		d.filesLoaded = saved.Loaded
		d.filesDir = saved.Dir
		d.filesPath = saved.Dir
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

func (d *desk) overviewView() {
	d.scrollPane("ui_app.go:1").Style(s.Grow(1), s.Padding(22), s.Gap(16)).Children(func() {
		// Hero
		hero := ui.Column().Style(s.Padding(26), s.Gap(14), s.Radius(18), ui.GradientFill(ui.LinearGradient{Angle: 125, From: s.Palette.
			Accent.Alpha(0.14), To: s.Palette.
			Surface}), s.BorderWidth(1), s.BorderColor(s.Palette.
			Accent.Alpha(0.22))).Children(func() {
			ui.Text(L("编排写内容，任务选主机")).Style(s.FontSize(24), s.FontWeight(s.Bold))
			ui.Text(L("编排包保存脚本、输入文件和结果路径；任务选择编排包与主机，保存后可反复运行。日志按任务名称和 ID 生成。")).
				Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxLines(3))
			ui.Row().Style(s.Gap(8)).Children(func() {
				primaryIconButton(iconLayers, L("新建编排包")).OnClick(func() {
					d.newFlow()
				})
				labeledIconButton(iconPlay, L("任务中心")).OnClick(func() {
					d.openTasks()
				})
				labeledIconButton(iconTerminal, L("本地终端")).OnClick(func() {
					d.openLocalTerminal()
				})
			})
		})
		_ = hero

		ui.Row().Style(s.Gap(12)).Children(func() {
			d.statCard(L("主机"), fmt.Sprintf("%d", len(d.hosts)), L("已纳管"))
			d.statCard(L("已连接"), fmt.Sprintf("%d", d.connectedCount()), L("当前会话"))
			d.statCard(L("任务"), fmt.Sprintf("%d", len(d.tasks)), L("可重复运行"))
			if d.settings.LogEnabled {
				d.statCard(L("执行日志"), L("已开启"), L("设置中管理"))
			} else {
				d.statCard(L("执行日志"), L("已关闭"), L("设置中可开启"))
			}
		})

		// Hosts
		card(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				sectionTitle(L("主机"), fmt.Sprintf(L("%d 台主机，按分组与名称排序"), len(d.hosts)))
				ui.Row().Style(s.Grow(1))
				if len(d.hosts) > 0 {
					ui.Button(L("全选")).OnClick(func() {
						for _, h := range d.filteredHosts() {
							d.selection.Add(h.ID)
						}
						d.multiSelecting = d.selection.Len() > 0
					})
					ui.Button(L("清空")).OnClick(func() {
						d.clearHostSelection()
					})
				}
			})
			if len(d.hosts) == 0 {
				d.emptyHosts()
				return
			}
			d.overviewHostsTable()
		})

		ui.Row().Style(s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1)).Children(func() {
				card(func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Row().Style(s.Width(34), s.Height(34), s.Radius(9), s.Background(s.Palette.Accent.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(iconSettings).Style(s.Width(19), s.Height(19), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(L("运行设置")).Style(s.FontSize(14), s.FontWeight(s.Bold))
							ui.Text(L("日志、SSH 配置同步与凭据库")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						})
					})
					ui.Text(d.settingsSummary()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(d.settingsTerminalSummary()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					ui.Text(d.settingsSSHSummary()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					ui.Row().Children(func() {
						ui.Button(L("打开设置")).OnClick(func() {
							d.openSettings()
						})
					})
				})
			})
			ui.Column().Style(s.Grow(1)).Children(func() {
				card(func() {
					ui.Text(L("编排与任务")).Style(s.FontSize(14), s.FontWeight(s.Bold))
					d.flowRow("1", L("编排包"), L("脚本、输入文件、结果路径；可导出给别人"))
					d.flowRow("2", L("任务"), L("选择编排包，再按分组或单机选择主机"))
					d.flowRow("3", L("运行"), L("保存后可重复执行，日志按任务名称和 ID 生成"))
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

func (d *desk) statCard(label, value, hint string) {
	ui.Column().Style(s.Grow(1), s.Padding(16), s.Gap(4), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: s.RGBA(24, 21, 30, 0.05)})).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.FontSize(19), s.FontWeight(s.Bold), s.SingleLine(true))
		ui.Text(hint).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
}

func (d *desk) flowRow(n, title, desc string) {
	ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Width(22), s.Height(22), s.Radius(11), s.Background(s.Palette.Accent.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(n).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold))
			ui.Text(desc).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
	})
}

func (d *desk) overviewHostsTable() {
	c := ui.Current()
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
	cols := []tableColumn{
		{Title: L("主机")},
		{Title: L("分组"), Width: 100},
		{Title: L("认证"), Width: 104},
		{Title: L("状态"), Width: 100},
		{Title: L("主机密钥"), Width: 200},
		{Title: L("操作"), Width: 110},
	}
	if w := c.Size().Get().Width; w < 1250 {
		cols[1].Width = 86
		cols[2].Width = 88
		cols[3].Width = 88
		cols[4].Width = 128
		cols[5].Width = 96
		if w < 1040 {
			cols[4].Hidden = true
		}
		if w < 900 {
			cols[1].Hidden = true
		}
	}
	d.hostTable.OnActivate = func(row int) {
		if row >= 0 && row < len(hosts) {
			d.openHostDoubleClick(hosts[row])
		}
	}
	table := tableView(d, "hosts", &d.hostTable, cols, len(hosts), func(row, col int) {
		h := hosts[row]
		st := d.status[h.ID]
		textColor, mutedColor := s.Palette.Text, s.Palette.TextMuted
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			switch col {
			case 0:
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(5, 5)).Children(func() {
					hostProtocolTile(hostproto.ProtocolOf(h), st, false)
					ui.Column().Style(s.Gap(1)).Children(func() {
						ui.Text(h.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(textColor), s.SingleLine(true))
						ui.Text(hostTileDetail(h)).Style(s.FontSize(10), s.TextColor(mutedColor), s.SingleLine(true)).
							Tooltip(hostProtocolLine(h))
					})
				})
			case 1:
				ui.Text(valueOr(h.Group, "—")).Style(s.FontSize(11), s.TextColor(mutedColor), s.SingleLine(true))
			case 2:
				ui.Row().Style(s.Padding(2, 0)).Children(func() {
					pill(authShort(h), s.Palette.Accent)
				})
			case 3:
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					hostPresenceDot(st)
					color := hostPresenceColor(st)
					ui.Text(statusText(st)).Style(s.FontSize(11), s.TextColor(color))
				})
			case 4:
				fp := "—"
				if hostproto.ProtocolOf(h) == ProtocolSSH {
					fp = shortFingerprint(h.Fingerprint)
				}
				ui.Text(fp).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(mutedColor), s.SingleLine(true))
			case 5:
				ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
					openLabel := L("连接")
					if hostproto.IsFTP(h.Protocol) {
						openLabel = L("打开")
					}
					ui.Button(openLabel).OnClick(func() {
						d.openHostPrimary(h)
					})
					deleteIcon, deleteLabel := iconTrash, L("删除主机")
					if hostproto.IsAgent(h.Protocol) {
						deleteIcon, deleteLabel = iconEyeOff, L("隐藏 Agent")
					}
					iconButton(deleteIcon, deleteLabel).OnClick(func() {
						d.confirmDeleteHosts([]string{h.ID})
					})
				})
			}
		})
	})
	tableHeight := float32(36 + d.hostTable.RowHeight*float32(len(hosts)))
	if tableHeight < 150 {
		tableHeight = 150
	}
	if tableHeight > 250 {
		tableHeight = 250
	}
	table.Style(s.Height(tableHeight))
	if false && d.overviewAt >= 0 && d.overviewAt < len(hosts) {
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

func (d *desk) emptyHosts() {
	ui.Column().Style(s.Padding(28, 32), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Width(44), s.Height(44), s.Radius(22), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(iconServer).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.Accent))
		})
		ui.Text(L("还没有主机")).Style(s.FontSize(15), s.FontWeight(s.Bold))
		ui.Text(L("先添加一台服务器，再选择凭据或填写密码/私钥，即可自动登录。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			primaryIconButton(iconPlus, L("添加第一台主机")).OnClick(func() {
				d.openNewHost()
			})
			labeledIconButton(iconSettings, L("设置同步")).OnClick(func() {
				d.openSettings()
			})
		})
	})
}

// auxView ties an auxiliary native window to its own version signal. MyGo 1.0
// runs a view once, so a window that built its content without reading a
// signal would keep the state it opened with (for example, the editor's
// loading placeholder). Each window has its own signal: a signal belongs to
// the window that reads it, and rebuilding one window must not re-enter
// another window's engine.
func auxView(ver *ui.Signal[int], build func()) {
	ui.Dynamic(func() {
		ver.Get()
		build()
	})
}
