package executor

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"crypto/tls"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/essentialkaos/ek/v14/errors"
	"github.com/essentialkaos/ek/v14/fmtc"
	"github.com/essentialkaos/ek/v14/fmtutil/panel"
	"github.com/essentialkaos/ek/v14/fsutil"
	"github.com/essentialkaos/ek/v14/log"
	"github.com/essentialkaos/ek/v14/req"
	"github.com/essentialkaos/ek/v14/strutil"
	"github.com/essentialkaos/ek/v14/system"
	"github.com/essentialkaos/ek/v14/terminal"
	"github.com/essentialkaos/ek/v14/terminal/tty"
	"github.com/essentialkaos/ek/v14/timeutil"
	"github.com/essentialkaos/ek/v14/tmp"

	"github.com/creack/pty"

	"github.com/essentialkaos/bibop/action"
	"github.com/essentialkaos/bibop/recipe"
	"github.com/essentialkaos/bibop/render"
)

// ////////////////////////////////////////////////////////////////////////////////// //

const MAX_STORAGE_SIZE = 8 * 1024 * 1024 // 8 MB

// INTERRUPT_GRACE_PERIOD is time to wait for child processes to stop before force kill
const INTERRUPT_GRACE_PERIOD = 500 * time.Millisecond

// ////////////////////////////////////////////////////////////////////////////////// //

// Executor is executor struct
type Executor struct {
	config     *Config         // Configuration
	start      time.Time       // Time when recipe execution started
	passes     int             // Number of passed commands
	fails      int             // Number of failed commands
	skipped    int             // Number of skipped commands
	logger     *log.Logger     // Pointer to logger
	wrkDirObjs map[string]bool // Map with working dir objects

	mu          sync.Mutex   // Mutex for process groups
	pgids       []int        // Process groups of started commands
	interrupted atomic.Bool  // Interrupt flag
	finished    atomic.Bool  // Recipe execution finished flag
	signalCode  atomic.Int32 // Exit code for received signal
}

// ExecutorConfig contains executor configuration
type Config struct {
	ErrsDir        string
	Pause          float64
	DebugLines     int
	Quiet          bool
	DisableCleanup bool
}

// ValidationConfig is config for validation
type ValidationConfig struct {
	Tags               []string
	IgnorePackages     bool
	IgnoreDependencies bool
	IgnorePrivileges   bool
}

// CommandEnv is command env
type CommandEnv struct {
	cmd    *exec.Cmd
	output *action.OutputContainer
	term   *PTY
}

// PTY contains pseudo-terminal structs
type PTY struct {
	mu  sync.RWMutex
	pty *os.File
	tty *os.File
}

// ////////////////////////////////////////////////////////////////////////////////// //

var handlers = map[string]action.Handler{
	recipe.ACTION_WAIT:            action.Wait,
	recipe.ACTION_CHDIR:           action.Chdir,
	recipe.ACTION_MODE:            action.Mode,
	recipe.ACTION_OWNER:           action.Owner,
	recipe.ACTION_EXIST:           action.Exist,
	recipe.ACTION_LINK:            action.Link,
	recipe.ACTION_READABLE:        action.Readable,
	recipe.ACTION_WRITABLE:        action.Writable,
	recipe.ACTION_EXECUTABLE:      action.Executable,
	recipe.ACTION_DIR:             action.Dir,
	recipe.ACTION_EMPTY:           action.Empty,
	recipe.ACTION_EMPTY_DIR:       action.EmptyDir,
	recipe.ACTION_CHECKSUM:        action.Checksum,
	recipe.ACTION_CHECKSUM_READ:   action.ChecksumRead,
	recipe.ACTION_FILE_CONTAINS:   action.FileContains,
	recipe.ACTION_COPY:            action.Copy,
	recipe.ACTION_MOVE:            action.Move,
	recipe.ACTION_TOUCH:           action.Touch,
	recipe.ACTION_MKDIR:           action.Mkdir,
	recipe.ACTION_REMOVE:          action.Remove,
	recipe.ACTION_CHMOD:           action.Chmod,
	recipe.ACTION_CHOWN:           action.Chown,
	recipe.ACTION_TRUNCATE:        action.Truncate,
	recipe.ACTION_CLEANUP:         action.Cleanup,
	recipe.ACTION_PROCESS_WORKS:   action.ProcessWorks,
	recipe.ACTION_WAIT_PID:        action.WaitPID,
	recipe.ACTION_WAIT_FS:         action.WaitFS,
	recipe.ACTION_WAIT_CONNECT:    action.WaitConnect,
	recipe.ACTION_CONNECT:         action.Connect,
	recipe.ACTION_APP:             action.App,
	recipe.ACTION_ENV:             action.Env,
	recipe.ACTION_ENV_SET:         action.EnvSet,
	recipe.ACTION_USER_EXIST:      action.UserExist,
	recipe.ACTION_USER_ID:         action.UserID,
	recipe.ACTION_USER_GID:        action.UserGID,
	recipe.ACTION_USER_GROUP:      action.UserGroup,
	recipe.ACTION_USER_SHELL:      action.UserShell,
	recipe.ACTION_USER_HOME:       action.UserHome,
	recipe.ACTION_GROUP_EXIST:     action.GroupExist,
	recipe.ACTION_GROUP_ID:        action.GroupID,
	recipe.ACTION_SERVICE_PRESENT: action.ServicePresent,
	recipe.ACTION_SERVICE_ENABLED: action.ServiceEnabled,
	recipe.ACTION_SERVICE_WORKS:   action.ServiceWorks,
	recipe.ACTION_WAIT_SERVICE:    action.WaitService,
	recipe.ACTION_HTTP_STATUS:     action.HTTPStatus,
	recipe.ACTION_HTTP_HEADER:     action.HTTPHeader,
	recipe.ACTION_HTTP_CONTAINS:   action.HTTPContains,
	recipe.ACTION_HTTP_JSON:       action.HTTPJSON,
	recipe.ACTION_HTTP_SET_AUTH:   action.HTTPSetAuth,
	recipe.ACTION_HTTP_SET_HEADER: action.HTTPSetHeader,
	recipe.ACTION_LIB_LOADED:      action.LibLoaded,
	recipe.ACTION_LIB_HEADER:      action.LibHeader,
	recipe.ACTION_LIB_CONFIG:      action.LibConfig,
	recipe.ACTION_LIB_EXIST:       action.LibExist,
	recipe.ACTION_LIB_LINKED:      action.LibLinked,
	recipe.ACTION_LIB_RPATH:       action.LibRPath,
	recipe.ACTION_LIB_SONAME:      action.LibSOName,
	recipe.ACTION_LIB_EXPORTED:    action.LibExported,
	recipe.ACTION_PYTHON2_PACKAGE: action.Python2Package,
	recipe.ACTION_PYTHON3_PACKAGE: action.Python3Package,
	recipe.ACTION_TEMPLATE:        action.Template,
}

var temp *tmp.Temp
var tempDir string

// ////////////////////////////////////////////////////////////////////////////////// //

// NewExecutor create new executor struct
func NewExecutor(cfg *Config) *Executor {
	return &Executor{config: cfg}
}

// ////////////////////////////////////////////////////////////////////////////////// //

// Validate validates recipe
func (e *Executor) Validate(r *recipe.Recipe, cfg *ValidationConfig) []error {
	errs := errors.NewBundle()

	errs.Add(checkRecipeWorkingDir(r))
	errs.Add(checkRecipeTags(r, cfg.Tags))
	errs.Add(checkRecipeVariables(r))

	if !cfg.IgnorePrivileges {
		errs.Add(checkRecipePrivileges(r))
	}

	if !cfg.IgnorePackages {
		errs.Add(checkPackages(r))
	}

	if !cfg.IgnoreDependencies {
		errs.Add(checkDependencies(r))
	}

	if errs.IsEmpty() {
		return nil
	}

	return errs.All()
}

// Run run recipe on given executor
func (e *Executor) Run(rr render.Renderer, r *recipe.Recipe, tags []string) (bool, error) {
	cwd, err := os.Getwd()

	if err != nil {
		return false, fmt.Errorf("Can't get current working directory: %v", err)
	}

	if r.Dir != "" {
		err = os.Chdir(r.Dir)

		if err != nil {
			return false, fmt.Errorf("Can't change working directory to %q: %v", r.Dir, err)
		}

		defer os.Chdir(cwd) //nolint:errcheck
	}

	rr.Start(r)

	e.wrkDirObjs = getWorkingDirObjects(r.Dir)

	e.resetState()

	var cleanupOnce sync.Once

	cleanup := func() {
		cleanupOnce.Do(func() {
			cleanTempData()

			for _, err := range cleanupWorkingDir(e, r.Dir) {
				terminal.Error("Warning: %v", err)
			}
		})
	}

	sigChan := make(chan os.Signal, 1)
	doneChan := make(chan struct{})

	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	defer func() {
		signal.Stop(sigChan)
		close(doneChan)
	}()

	go e.handleSignals(sigChan, doneChan, cleanup)

	applyRecipeOptions(e, rr, r)
	processRecipe(e, rr, r, tags)

	e.finished.Store(true)

	rr.Result(e.passes, e.fails, e.skipped)

	cleanup()

	return e.fails == 0, nil
}

// ////////////////////////////////////////////////////////////////////////////////// //

// handleSignals handles interrupt signals: first signal stops execution and cleans
// up, second signal terminates the process immediately
func (e *Executor) handleSignals(sigChan chan os.Signal, doneChan chan struct{}, cleanup func()) {
	select {
	case sig, ok := <-sigChan:
		if !ok {
			return
		}

		// If the recipe already finished, let Run return normally
		if e.finished.Load() {
			return
		}

		e.interrupted.Store(true)
		e.signalCode.Store(int32(exitCodeForSignal(sig)))

		// Second signal terminates the process immediately, even if cleanup hangs
		go func() {
			<-sigChan
			os.Exit(int(e.signalCode.Load()))
		}()

		e.killProcessGroups()
		cleanup()

		os.Exit(int(e.signalCode.Load()))
	case <-doneChan:
		return
	}
}

// exitCodeForSignal returns conventional exit code for given signal
func exitCodeForSignal(sig os.Signal) int {
	if s, ok := sig.(syscall.Signal); ok {
		return 128 + int(s)
	}

	return 130
}

// ////////////////////////////////////////////////////////////////////////////////// //

// resetState resets executor state before run
func (e *Executor) resetState() {
	e.mu.Lock()
	e.pgids = nil
	e.mu.Unlock()

	e.interrupted.Store(false)
	e.finished.Store(false)
	e.signalCode.Store(0)

	e.passes, e.fails, e.skipped = 0, 0, 0
}

// addProcessGroup remembers process group of started command
func (e *Executor) addProcessGroup(pgid int) {
	if pgid <= 0 {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	e.pgids = append(e.pgids, pgid)
}

// removeProcessGroup forgets process group of finished command
func (e *Executor) removeProcessGroup(pgid int) {
	e.mu.Lock()
	defer e.mu.Unlock()

	for i, known := range e.pgids {
		if known == pgid {
			e.pgids = append(e.pgids[:i], e.pgids[i+1:]...)
			break
		}
	}
}

// killProcessGroups terminates all started commands (with grace period before SIGKILL)
func (e *Executor) killProcessGroups() {
	e.mu.Lock()
	pgids := make([]int, len(e.pgids))
	copy(pgids, e.pgids)
	e.pgids = nil
	e.mu.Unlock()

	for _, pgid := range pgids {
		syscall.Kill(-pgid, syscall.SIGTERM) //nolint:errcheck
	}

	time.Sleep(INTERRUPT_GRACE_PERIOD)

	for _, pgid := range pgids {
		syscall.Kill(-pgid, syscall.SIGKILL) //nolint:errcheck
	}
}

// ////////////////////////////////////////////////////////////////////////////////// //

// PTY returns pointer to pty file
func (t *PTY) PTY() *os.File {
	if t == nil {
		return nil
	}

	t.mu.RLock()
	defer t.mu.RUnlock()

	return t.pty
}

// Close closes tty and pty
func (t *PTY) Close() {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.pty != nil {
		t.pty.Close()
		t.pty = nil
	}

	if t.tty != nil {
		t.tty.Close()
		t.tty = nil
	}
}

// ////////////////////////////////////////////////////////////////////////////////// //

// applyRecipeOptions applies recipe options to executor
func applyRecipeOptions(e *Executor, rr render.Renderer, r *recipe.Recipe) {
	if r.HTTPSSkipVerify {
		req.Global.Init().Transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
}

// processRecipe execute commands in recipe
func processRecipe(e *Executor, rr render.Renderer, r *recipe.Recipe, tags []string) {
	var finished bool

	lastSkippedGroupID := recipe.MAX_GROUP_ID

	e.start = time.Now()
	e.skipped = len(r.Commands)

	for index, command := range r.Commands {
		if e.interrupted.Load() {
			return
		}

		if r.LockWorkdir && r.Dir != "" {
			os.Chdir(r.Dir) // Set current dir to working dir for every command
		}

		isLastCommand := index+1 == len(r.Commands)

		if skipCommand(command, tags, lastSkippedGroupID, finished) {
			lastSkippedGroupID = command.GroupID
			rr.CommandSkipped(command, isLastCommand)
			continue
		}

		command.Started = time.Now()
		rr.CommandStarted(command)

		ok := runCommand(e, rr, command)

		e.skipped--

		if !ok {
			e.fails++

			lastSkippedGroupID = command.GroupID

			// Report remaining commands as skipped instead of stopping the loop,
			// so all renderers stay consistent with the recipe size
			if r.FastFinish {
				finished = true

				if !r.HasTeardown() {
					continue
				}
			}
		} else {
			e.passes++

			rr.CommandDone(command, isLastCommand)
		}

		if e.config.Pause > 0 {
			time.Sleep(timeutil.ToSeconds(e.config.Pause))
		} else if r.Delay > 0 {
			time.Sleep(timeutil.ToSeconds(r.Delay))
		}
	}
}

// runCommand executes command and all actions
func runCommand(e *Executor, rr render.Renderer, c *recipe.Command) bool {
	var err error
	var cmdEnv *CommandEnv

	if !c.IsHollow() {
		cmdEnv, err = execCommand(e, c)

		if err != nil {
			notifyCommandOutput(rr, c, cmdEnv)
			rr.CommandFailed(c, err)

			logError(e, c, nil, cmdEnv, err)

			return false
		}
	}

	for index, action := range c.Actions {
		action.Started = time.Now()
		rr.ActionStarted(action)

		err = runAction(action, cmdEnv)

		if err != nil {
			notifyCommandOutput(rr, c, cmdEnv)
			rr.ActionFailed(action, err)
		} else {
			rr.ActionDone(action, index+1 == len(c.Actions))
		}

		if err != nil {
			_, isTerminal := rr.(*render.TerminalRenderer)

			// Print debug panel only for interactive terminal output, so it can't
			// corrupt machine-readable output (json/xml/tap) or piped logs
			if isTerminal && tty.IsTTY() && !e.config.Quiet && cmdEnv != nil && !cmdEnv.output.IsEmpty() {
				fmtc.NewLine()
				panel.Panel(
					"☴ OUTPUT", "{y}",
					fmt.Sprintf("The last %d lines from command output", e.config.DebugLines),
					cmdEnv.output.Tail(e.config.DebugLines), panel.BOTTOM_LINE,
				)
			}

			logError(e, c, action, cmdEnv, err)
			return false
		}
	}

	return true
}

// notifyCommandOutput provides captured command output to output-aware renderers
func notifyCommandOutput(rr render.Renderer, c *recipe.Command, cmdEnv *CommandEnv) {
	if cmdEnv == nil || cmdEnv.output == nil {
		return
	}

	outputRenderer, ok := rr.(render.OutputRenderer)

	if !ok {
		return
	}

	outputRenderer.CommandOutput(c, cmdEnv.output)
}

// execCommand executes command
func execCommand(e *Executor, c *recipe.Command) (*CommandEnv, error) {
	var err error

	cmdEnv := &CommandEnv{}

	cmdEnv.cmd, err = createCommand(c)

	if err != nil {
		return nil, err
	}

	cmdEnv.term, err = createPTY(cmdEnv.cmd)

	if err != nil {
		return nil, err
	}

	cmdEnv.output = action.NewOutputContainer(MAX_STORAGE_SIZE)

	err = cmdEnv.cmd.Start()

	if err != nil {
		cmdEnv.term.Close()
		return nil, err
	}

	// Register process group before the waiter goroutine, so a fast-exiting
	// command can't be removed before it is added
	e.addProcessGroup(cmdEnv.cmd.Process.Pid)

	go outputIOLoop(cmdEnv)

	go func(cmd *exec.Cmd) {
		cmd.Wait() //nolint:errcheck

		if cmd.Process != nil {
			e.removeProcessGroup(cmd.Process.Pid)
		}
	}(cmdEnv.cmd)

	return cmdEnv, nil
}

// createCommand creates command
func createCommand(c *recipe.Command) (*exec.Cmd, error) {
	if strings.TrimSpace(c.GetCmdline()) == "" {
		return nil, fmt.Errorf("Command is empty")
	}

	var cmdSlice []string

	if c.User != "" {
		if !system.IsUserExist(c.User) {
			return nil, fmt.Errorf("Can't execute the command: user %s doesn't exist on the system", c.User)
		}

		cmdSlice = append(cmdSlice, "/sbin/runuser", "-s", "/bin/bash", c.User, "-c")

		if c.Recipe.Unbuffer {
			cmdSlice = append(cmdSlice, "stdbuf -o0 -e0 -i0 "+c.GetCmdline())
		} else {
			cmdSlice = append(cmdSlice, c.GetCmdline())
		}
	} else {
		if c.Recipe.Unbuffer {
			cmdSlice = append(cmdSlice, "stdbuf", "-o0", "-e0", "-i0")
		}

		cmdSlice = append(cmdSlice, c.GetCmdlineArgs()...)
	}

	if len(cmdSlice) == 0 {
		return nil, fmt.Errorf("Command is empty")
	}

	cmd := exec.Command(cmdSlice[0], cmdSlice[1:]...)

	if len(c.Env) != 0 {
		cmd.Env = append(os.Environ(), c.Env...)
	}

	return cmd, nil
}

// runAction run action on command
func runAction(a *recipe.Action, cmdEnv *CommandEnv) error {
	var err error
	var tmpDir string

	if a.Name == recipe.ACTION_BACKUP || a.Name == recipe.ACTION_BACKUP_RESTORE {
		tmpDir, err = getTempDir()

		if err != nil {
			return err
		}
	}

	switch a.Name {
	case recipe.ACTION_OUTPUT_CONTAINS, recipe.ACTION_OUTPUT_MATCH, recipe.ACTION_OUTPUT_TRIM:
		time.Sleep(25 * time.Millisecond)
	}

	switch a.Name {
	case recipe.ACTION_EXIT, recipe.ACTION_EXPECT, recipe.ACTION_PRINT,
		recipe.ACTION_WAIT_OUTPUT, recipe.ACTION_OUTPUT_CONTAINS,
		recipe.ACTION_OUTPUT_EMPTY, recipe.ACTION_OUTPUT_MATCH,
		recipe.ACTION_OUTPUT_TRIM, recipe.ACTION_SIGNAL:

		if cmdEnv == nil {
			return fmt.Errorf("Action %q doesn't support hollow commands (without executing binary)", a.Name)
		}
	}

	switch a.Name {
	case recipe.ACTION_EXIT:
		return action.Exit(a, cmdEnv.cmd)
	case recipe.ACTION_EXPECT:
		return action.Expect(a, cmdEnv.output)
	case recipe.ACTION_PRINT:
		return action.Input(a, cmdEnv.term.PTY(), cmdEnv.output)
	case recipe.ACTION_WAIT_OUTPUT:
		return action.WaitOutput(a, cmdEnv.output)
	case recipe.ACTION_OUTPUT_CONTAINS:
		return action.OutputContains(a, cmdEnv.output)
	case recipe.ACTION_OUTPUT_EMPTY:
		return action.OutputEmpty(a, cmdEnv.output)
	case recipe.ACTION_OUTPUT_MATCH:
		return action.OutputMatch(a, cmdEnv.output)
	case recipe.ACTION_OUTPUT_TRIM:
		return action.OutputTrim(a, cmdEnv.output)
	case recipe.ACTION_BACKUP:
		return action.Backup(a, tmpDir)
	case recipe.ACTION_BACKUP_RESTORE:
		return action.BackupRestore(a, tmpDir)
	case recipe.ACTION_SIGNAL:
		return action.Signal(a, cmdEnv.cmd)
	}

	handler, ok := handlers[a.Name]

	if !ok {
		return fmt.Errorf("Can't find handler for action %q", a.Name)
	}

	return handler(a)
}

// createPTY creates pseudo-terminal
func createPTY(cmd *exec.Cmd) (*PTY, error) {
	p, t, err := pty.Open()

	if err != nil {
		return nil, err
	}

	cmd.Stdin, cmd.Stdout, cmd.Stderr = t, t, t
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}

	pty.Setsize(p, &pty.Winsize{Rows: 80, Cols: 256})

	return &PTY{pty: p, tty: t}, nil
}

// outputIOLoop reads data from reader and writes it to output store
func outputIOLoop(cmdEnv *CommandEnv) {
	buf := make([]byte, 8192)

	pty := cmdEnv.term.PTY()

	if pty == nil {
		return
	}

	for {
		n, err := pty.Read(buf[:cap(buf)])

		if n > 0 {
			cmdEnv.output.Write(buf[:n])
		}

		if err != nil {
			cmdEnv.term.Close()
			return
		}
	}
}

// skipCommand returns true if command should be skipped
func skipCommand(c *recipe.Command, tags []string, lastSkippedGroupID uint8, finished bool) bool {
	switch {
	case c.Tag == recipe.TEARDOWN_TAG:
		return false
	case c.GroupID == lastSkippedGroupID:
		return true
	case finished:
		return true
	case c.Tag == "":
		return false
	}

	return !slices.Contains(tags, c.Tag) && !slices.Contains(tags, "*")
}

// logError saves output data into a file
func logError(e *Executor, c *recipe.Command, a *recipe.Action, ce *CommandEnv, err error) {
	if e.config.ErrsDir == "" {
		return
	}

	recipeName := strutil.Exclude(filepath.Base(c.Recipe.File), ".recipe")

	if e.logger == nil {
		err := setupLogger(e, fmt.Sprintf("%s/%s.log", e.config.ErrsDir, recipeName))

		if err != nil {
			fmt.Printf("{r}Can't create error log: %v{!}\n", err)
			return
		}
	}

	ts := time.Now().UnixMicro()
	origin := getErrorOrigin(c, a, ts)

	e.logger.Info("(%s) %v", origin, err)

	if ce != nil && !ce.output.IsEmpty() {
		output := fmt.Sprintf("%s-output-%d.log", recipeName, ts)
		err := os.WriteFile(fmt.Sprintf("%s/%s", e.config.ErrsDir, output), ce.output.Bytes(), 0644)

		if err != nil {
			e.logger.Info("(%s) Can't save output data: %v", origin, err)
		}
	}
}

// getErrorOrigin returns info about error origin
func getErrorOrigin(c *recipe.Command, a *recipe.Action, ts int64) string {
	switch a {
	case nil:
		return fmt.Sprintf(
			"ts: %d | command: %d | line: %d",
			ts, c.Index()+1, c.Line,
		)
	default:
		return fmt.Sprintf(
			"ts: %d | command: %d | action: %d:%s | line: %d",
			ts, c.Index()+1, a.Index()+1, a.Name, a.Line,
		)
	}
}

// setupLogger configures logger
func setupLogger(e *Executor, file string) error {
	var err error

	e.logger, err = log.New(file, 0644)

	return err
}

// getTempDir return path to directory for temporary data
func getTempDir() (string, error) {
	if tempDir != "" {
		return tempDir, nil
	}

	var err error

	temp, err = tmp.NewTemp()

	if err != nil {
		return "", fmt.Errorf("Can't create directory for temporary data: %v", err)
	}

	tempDir, err = temp.MkDir("bibop")

	if err != nil {
		return "", fmt.Errorf("Can't create directory for temporary data: %v", err)
	}

	return tempDir, nil
}

// cleanTempData removes temporary data
func cleanTempData() {
	if temp == nil {
		return
	}

	temp.Clean()
}

// getWorkingDirObjects returns map with all objects in working dir
func getWorkingDirObjects(workingDir string) map[string]bool {
	targets := fsutil.ListAll(workingDir, false)
	fsutil.ListToAbsolute(workingDir, targets)

	if len(targets) == 0 {
		return nil
	}

	result := make(map[string]bool)

	for _, target := range targets {
		result[target] = true
	}

	return result
}

// cleanupWorkingDir cleanup working dir and returns errors (if any)
func cleanupWorkingDir(e *Executor, workingDir string) []error {
	if e.config.DisableCleanup {
		return nil
	}

	var errs []error

	targets := fsutil.ListAll(workingDir, false)
	fsutil.ListToAbsolute(workingDir, targets)

	for _, target := range targets {
		if e.wrkDirObjs != nil && e.wrkDirObjs[target] {
			continue
		}

		err := os.RemoveAll(target)

		if err != nil {
			errs = append(errs, fmt.Errorf("Can't remove %q: %v", target, err))
		}
	}

	return errs
}
