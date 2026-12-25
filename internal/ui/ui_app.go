package ui

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/agentproto"
	"github.com/wuhen8/fletra/internal/hostimport"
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
	selection      *ui.Set[string]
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
	modalOpens         map[*bool]*ui.Signal[bool]
	modalCloses        map[*bool]func()
	modalWatched       map[*bool]bool
	modalSlots         map[*bool]*modalSlot
	alertSlots         map[*bool]*alertSlot
	dialogSyncPosted   bool
	navVer             *ui.Signal[int]
	navListVer         *ui.Signal[int]
	headerVer          *ui.Signal[int]
	pageVer            *ui.Signal[int]
	modalDeclVer       *ui.Signal[int]
	hostStatusVer      *ui.Signal[int]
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
	flowScroll       scrollPos
	flowRightScroll  scrollPos

	tasks           []TaskConfig
	currentTask     string
	taskDraft       TaskConfig
	taskSearch      string
	taskScroll      scrollPos
	taskRightScroll scrollPos

	hostSel            *ui.Signal[string]
	fileSel            *ui.Signal[string]
	hostTableEl        ui.Element
	fileTableEl        ui.Element
	settingsNavEl      ui.Element
	settingsNavSel     *ui.Signal[string]
	settingsContentVer *ui.Signal[int]
	settingsNavWatched bool
	tableSelWatched    bool
	tablePointerRegion string
	tablePointerAction bool
	tableActivated     bool
	serialPorts        []string
	hostDrag           hostDragState
	hostDragVer        *ui.Signal[int]
	hostRects          map[string]ui.Rect
	groupRects         map[string]ui.Rect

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
		if ev.Kind == "host" || ev.NewHost {
			// A discovered or changed Agent only affects host lists and status
			// views; keep the open terminal page and modal layers mounted.
			d.updateHostSignals(func() { d.reloadHosts() })
			return
		}
		d.updateHostSignals(func() { d.syncAgentStatuses() })
	})
	app.Agents.Start()
	d.syncAgentStatuses()
	return d, nil
}
