// Package desktop shows the converter in a MyGo window of native UI.
//
// The window draws itself from Go: there is no web page and no bindings, and
// the view calls internal/app, which stays unaware of the desktop, so both
// entry points share one conversion implementation.
package desktop

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/chilfish/ncmconverter/internal/app"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Run starts the desktop application and returns when it quits.
//
// It is called by the shared binary when it is started without arguments.
func Run() error {
	a := newApp()
	mygo.App.SetName("NCMconverter")
	mygo.App.WhenReady(func() {
		a.build = buildInfo()
		mygo.App.SetMenu(newMenu(a))
		a.openWindow()
	})
	// With a listener the app does not quit with its last window. macOS keeps
	// it in the Dock, where a click opens a window again; elsewhere there is no
	// Dock to come back from, so quit.
	mygo.App.OnWindowAllClosed(func() {
		if runtime.GOOS != "darwin" {
			mygo.App.Quit()
		}
	})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			a.openWindow()
		}
	})
	return mygo.App.Run()
}

// entryProgress is how far the run has got with one queued source.
//
// It is one signal per source, so a report from the run wakes the row of the
// source it belongs to and nothing else, and the row reads all of it from one
// value.
type entryProgress struct {
	// scanned is set once the source has been expanded, so a source reads as
	// waiting rather than as holding nothing before that.
	scanned bool
	invalid bool
	total   int // containers this source owns in a run

	// The current run's tally for this source.
	started   bool
	done      int
	converted int
	skipped   int
	failed    int
}

// queueEntry is one source in the queue, and how far the run has got with it.
type queueEntry struct {
	path     string
	progress *ui.Signal[entryProgress]
}

// newQueueEntry queues path, waiting to be scanned.
func newQueueEntry(path string) *queueEntry {
	return &queueEntry{path: path, progress: ui.NewSignal(entryProgress{})}
}

// The states a queued source can be in, and the mark drawn before it.
const (
	kindPending = iota // waiting, or nothing to do yet
	kindActive         // being converted now
	kindDone           // converted, with nothing failed
	kindFailed         // converted, with failures
	kindEmpty          // holds no .ncm
	kindInvalid        // the path cannot be read
)

// statusOf is what a source shows beside its path, and the kind of mark
// before it.
func statusOf(p entryProgress, dryRun bool) (string, int) {
	switch {
	case p.invalid:
		return "路径不可用", kindInvalid
	case !p.scanned:
		return "待处理", kindPending
	case p.total == 0:
		return "无 .ncm", kindEmpty
	case p.done >= p.total:
		return resultTextOf(p, dryRun), outcomeKind(p.failed)
	case p.started:
		return fmt.Sprintf("转换中 · %d/%d", p.done, p.total), kindActive
	default:
		return fmt.Sprintf("待处理 · %d 个", p.total), kindPending
	}
}

// resultTextOf describes a source the run has finished.
func resultTextOf(p entryProgress, dryRun bool) string {
	if dryRun {
		return fmt.Sprintf("%d 个将转换", p.total)
	}
	parts := []string{fmt.Sprintf("%d 已转换", p.converted)}
	if p.skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d 跳过", p.skipped))
	}
	if p.failed > 0 {
		parts = append(parts, fmt.Sprintf("%d 失败", p.failed))
	}
	return strings.Join(parts, " · ")
}

// outcomeKind is the mark a source that finished shows.
func outcomeKind(failed int) int {
	if failed > 0 {
		return kindFailed
	}
	return kindDone
}

// App is what the window shows: the queue, the options and how the run is
// going.
//
// Its state is signals, which the view binds to and the conversion, on a
// goroutine of its own, changes through Window.Update. Signals the app makes
// here outlive the window's view, so a second window shows the same state.
type App struct {
	win   *mygo.Window
	run   runner
	build string
	// toastFn shows a message in the window, set once the view runs.
	toastFn func(string)

	// The queue and the options, which the controls write.
	queue        *ui.Signal[[]*queueEntry]
	output       *ui.Signal[string]
	template     *ui.Signal[string]
	depth        *ui.Signal[float64]
	threads      *ui.Signal[float64]
	tag          *ui.Signal[bool]
	skipExisting *ui.Signal[bool]
	dryRun       *ui.Signal[bool]

	// The run in flight, or the last one.
	hasRun    *ui.Signal[bool]
	running   *ui.Signal[bool]
	cancelRun context.CancelFunc
	owners    map[string]int // a container to the queue entry that owns it
	progress  *ui.Signal[float64]
	planned   *ui.Signal[int]
	done      *ui.Signal[int]
	counts    *ui.Signal[Result]
	summary   *ui.Signal[string]
	fault     *ui.Signal[string]
	logs      *ui.Signal[[]Report]
	firstDest string
	outputDir *ui.Signal[string]
	stats     *ui.Signal[string]
	scanToken int

	// The section the sidebar shows.
	section *ui.Signal[string]
}

// newApp returns the state the window shows before anything ran.
func newApp() *App {
	return &App{
		// The queue and the log hold slices, which == cannot compare: every
		// write wakes their readers.
		queue:    ui.NewSignalFunc[[]*queueEntry](nil, nil),
		output:   ui.NewSignal(""),
		template: ui.NewSignal(""),
		depth:    ui.NewSignal(0.0),
		threads:  ui.NewSignal(10.0),
		tag:      ui.NewSignal(true),

		skipExisting: ui.NewSignal(false),
		dryRun:       ui.NewSignal(false),

		hasRun:    ui.NewSignal(false),
		running:   ui.NewSignal(false),
		progress:  ui.NewSignal(0.0),
		planned:   ui.NewSignal(0),
		done:      ui.NewSignal(0),
		counts:    ui.NewSignal(Result{}),
		summary:   ui.NewSignal("尚未开始。"),
		fault:     ui.NewSignal(""),
		logs:      ui.NewSignalFunc[[]Report](nil, nil),
		outputDir: ui.NewSignal(""),
		stats:     ui.NewSignal(""),

		section: ui.NewSignal(sectionQueue),
	}
}

// openWindow creates the main window.
//
// Its title bar is hidden, so the view draws it under the window controls, and
// it carries a material that the sidebar shows through.
func (a *App) openWindow() {
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:     "NCMconverter",
		Width:     900,
		Height:    640,
		MinWidth:  680,
		MinHeight: 460,
		StateKey:  "main",
		// The view draws the title bar, so the window controls sit over it,
		// inset over the sidebar on macOS.
		TitleBarStyle:  mygo.TitleBarHiddenInset,
		TitleBarHeight: titleBarHeight,
		// The material shows wherever the view draws no background: the
		// sidebar has none, the content pane has one.
		Vibrancy: mygo.VibrancySidebar,
		Content:  ui.View(a.view),
	})
	// Files dropped anywhere the view does not take them, which is anywhere
	// once the queue is no longer empty.
	a.win.OnFileDrop(func(event *mygo.FileDropEvent) { a.addPaths(event.Paths) })
}

// buildInfo describes the running build, shown in the header.
func buildInfo() string {
	version := mygo.App.Version()
	if version == "" {
		version = "dev"
	} else {
		version = "v" + version
	}
	return fmt.Sprintf("%s · %s/%s", version, runtime.GOOS, runtime.GOARCH)
}

// newMenu builds the application menu.
func newMenu(a *App) *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "添加文件…", Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) { a.pickFiles() }},
			{Label: "添加文件夹…", Accelerator: "CmdOrCtrl+Shift+O", Click: func(*mygo.MenuItem, *mygo.Window) { a.pickDirectory() }},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Label: "转换", Submenu: []*mygo.MenuItem{
			{Label: "开始转换", Accelerator: "CmdOrCtrl+Return", Click: func(*mygo.MenuItem, *mygo.Window) { a.start() }},
			{Label: "取消", Click: func(*mygo.MenuItem, *mygo.Window) { a.cancel() }},
			mygo.Separator(),
			{Label: "打开输出目录", Click: func(*mygo.MenuItem, *mygo.Window) { a.openOutput() }},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

// update runs fn on the main thread, where the signals belong. Use it from
// goroutines; the view itself runs on the main thread and changes the state
// directly.
func (a *App) update(fn func()) {
	if a.win == nil {
		return
	}
	a.win.Update(fn)
}

// toast shows a message in the window.
func (a *App) toast(message string) {
	a.update(func() {
		if a.toastFn != nil {
			a.toastFn(message)
		}
	})
}

// pickFiles asks for containers and adds them to the queue.
//
// Dialogs block, and menu clicks and button clicks run on the main thread,
// which draws the view, so the dialog and the update happen on a goroutine of
// their own.
func (a *App) pickFiles() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   a.win,
			Title:    "选择 .ncm 文件",
			Filters:  []mygo.FileFilter{{Name: "NCM 文件", Extensions: []string{"ncm"}}},
			Multiple: true,
		})
		if err != nil {
			a.toast("选择文件失败：" + err.Error())
			return
		}
		a.update(func() { a.addPaths(paths) })
	}()
}

// pickDirectory asks for a directory and adds it to the queue.
func (a *App) pickDirectory() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    a.win,
			Title:     "选择文件夹",
			Directory: true,
		})
		if err != nil {
			a.toast("选择文件夹失败：" + err.Error())
			return
		}
		a.update(func() { a.addPaths(paths) })
	}()
}

// pickOutput asks for the output directory and fills the field with it.
func (a *App) pickOutput() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    a.win,
			Title:     "选择输出目录",
			Directory: true,
		})
		if err != nil {
			a.toast("选择输出目录失败：" + err.Error())
			return
		}
		if len(paths) == 0 {
			return
		}
		directory := paths[0]
		a.update(func() { a.output.Set(directory) })
	}()
}

// openOutput opens the directory the run wrote to with the file manager.
func (a *App) openOutput() {
	directory := a.outputDir.Peek()
	if directory == "" {
		return
	}
	go func() {
		if err := mygo.Shell.OpenPath(directory); err != nil {
			a.toast("打开目录失败：" + err.Error())
		}
	}()
}

// entries is the queue's sources, in order.
func (a *App) entries() []*queueEntry {
	return a.queue.Peek()
}

// paths is the queue's inputs, in order.
func (a *App) paths() []string {
	queue := a.entries()
	paths := make([]string, len(queue))
	for i, entry := range queue {
		paths[i] = entry.path
	}
	return paths
}

// holds reports whether the queue already has the path.
func (a *App) holds(path string) bool {
	return slices.ContainsFunc(a.entries(), func(entry *queueEntry) bool { return entry.path == path })
}

// addPaths adds the paths to the queue, without duplicates.
func (a *App) addPaths(paths []string) {
	queue := a.entries()
	next := make([]*queueEntry, len(queue), len(queue)+len(paths))
	copy(next, queue)
	changed := false
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" || slices.ContainsFunc(next, func(entry *queueEntry) bool { return entry.path == path }) {
			continue
		}
		next = append(next, newQueueEntry(path))
		changed = true
	}
	if !changed {
		return
	}
	a.queue.Set(next)
	a.refreshStats()
}

// removePath takes one input out of the queue.
func (a *App) removePath(path string) {
	queue := a.entries()
	next := slices.DeleteFunc(slices.Clone(queue), func(entry *queueEntry) bool { return entry.path == path })
	if len(next) == len(queue) {
		return
	}
	a.queue.Set(next)
	a.refreshStats()
}

// clearQueue empties the queue.
func (a *App) clearQueue() {
	a.queue.Set(nil)
	a.owners = nil
	a.refreshStats()
}

// refreshStats expands each source to count the containers it would convert,
// off the main thread so a large directory does not stall the view. It records
// the containers of each source, which is how a run's reports are later
// attributed to the source they came from.
func (a *App) refreshStats() {
	a.scanToken++
	token := a.scanToken
	queue := a.entries()
	if len(queue) == 0 {
		a.stats.Set("")
		return
	}
	paths := a.paths()
	depth := int(math.Round(a.depth.Peek()))
	a.stats.Set("正在统计…")
	go func() {
		owners, sizes := scanBySource(paths, depth)
		a.update(func() {
			// A slow scan must not overwrite the result of a newer one.
			if a.scanToken != token {
				return
			}
			a.owners = owners
			for i, entry := range queue {
				if i >= len(sizes) {
					break
				}
				total, invalid := sizes[i].total, sizes[i].invalid
				entry.progress.Update(func(p entryProgress) entryProgress {
					p.total, p.invalid, p.scanned = total, invalid, true
					return p
				})
			}
			a.stats.Set(a.statsLine())
		})
	}()
}

// statsLine describes the queue: how many sources, and how much work.
func (a *App) statsLine() string {
	containers := 0
	queue := a.entries()
	for _, entry := range queue {
		containers += entry.progress.Peek().total
	}
	return fmt.Sprintf("%d 个来源 · %d 个 .ncm", len(queue), containers)
}

// start begins a run. It is called on the main thread, from the button, the
// menu or the shortcut, and returns at once.
func (a *App) start() {
	queue := a.entries()
	if a.running.Peek() || len(queue) == 0 {
		return
	}
	request := a.request()
	paths := a.paths()
	ctx, cancel := context.WithCancel(context.Background())

	// Every source starts over, so the queue shows this run's progress. What
	// the scan found stays, as the run expands the sources again anyway.
	for _, entry := range queue {
		entry.progress.Update(func(p entryProgress) entryProgress {
			p.started, p.done = false, 0
			p.converted, p.skipped, p.failed = 0, 0, 0
			return p
		})
	}
	a.hasRun.Set(true)
	a.running.Set(true)
	a.cancelRun = cancel
	a.owners = nil
	a.progress.Set(0)
	a.planned.Set(0)
	a.done.Set(0)
	a.counts.Set(Result{})
	a.logs.Set(nil)
	a.firstDest = ""
	a.outputDir.Set("")
	a.fault.Set("")
	a.summary.Set(progressSummary(0, 0))

	go a.runRequest(ctx, request, paths)
}

// cancel stops the run in progress. A run that is not running ignores it.
func (a *App) cancel() {
	if a.cancelRun != nil {
		a.cancelRun()
	}
}

// request snapshots the queue and the options into what a run takes.
func (a *App) request() Request {
	return Request{
		Inputs:         a.paths(),
		Output:         strings.TrimSpace(a.output.Peek()),
		OutputTemplate: strings.TrimSpace(a.template.Peek()),
		Tag:            a.tag.Peek(),
		Depth:          int(math.Round(a.depth.Peek())),
		Threads:        int(math.Round(a.threads.Peek())),
		DryRun:         a.dryRun.Peek(),
		SkipExisting:   a.skipExisting.Peek(),
	}
}

// runRequest converts off the main thread, handing every result back to the
// view as it happens and the summary at the end.
func (a *App) runRequest(ctx context.Context, request Request, paths []string) {
	// Expand the sources first, so each report can be attributed to the source
	// it came from and the progress bar has a denominator.
	owners, sizes := scanBySource(paths, request.Depth)
	a.update(func() {
		a.owners = owners
		a.planned.Set(len(owners))
		for i, entry := range a.entries() {
			if i >= len(sizes) {
				break
			}
			total, invalid := sizes[i].total, sizes[i].invalid
			entry.progress.Update(func(p entryProgress) entryProgress {
				p.total, p.invalid, p.scanned = total, invalid, true
				return p
			})
		}
		a.summary.Set(progressSummary(0, len(owners)))
	})

	result, err := a.run.convert(ctx, request, func(report Report) {
		a.update(func() { a.record(report) })
	})
	a.update(func() { a.finish(result, err) })
}

// record adds one container's result to the log, the tally and the source it
// came from. It runs on the main thread, where the view reads the same state.
func (a *App) record(report Report) {
	a.logs.Update(func(logs []Report) []Report { return append(logs, report) })
	a.done.Update(func(n int) int { return n + 1 })
	done := a.done.Peek()
	a.counts.Update(func(counts Result) Result {
		counts.Total++
		switch report.Outcome {
		case string(app.OutcomeConverted):
			counts.Converted++
		case string(app.OutcomeSkipped):
			counts.Skipped++
		case string(app.OutcomeFailed):
			counts.Failed++
		}
		return counts
	})
	if report.Dest != "" && a.firstDest == "" {
		a.firstDest = report.Dest
	}
	if index, ok := a.owners[report.Source]; ok {
		queue := a.entries()
		if index < len(queue) && queue[index].path == report.Source {
			queue[index].progress.Update(func(p entryProgress) entryProgress {
				p.started = true
				p.done++
				switch report.Outcome {
				case string(app.OutcomeConverted), string(app.OutcomePlanned):
					p.converted++
				case string(app.OutcomeSkipped):
					p.skipped++
				case string(app.OutcomeFailed):
					p.failed++
				}
				return p
			})
		}
	}
	planned := a.planned.Peek()
	if planned > 0 {
		a.progress.Set(float64(done) / float64(planned))
	}
	a.summary.Set(progressSummary(done, planned))
}

// finish ends a run: the summary, and where "open the output directory" goes.
func (a *App) finish(result Result, err error) {
	a.running.Set(false)
	a.cancelRun = nil
	a.progress.Set(1)
	a.counts.Set(result)
	if err != nil {
		a.fault.Set(err.Error())
		a.summary.Set("")
		return
	}
	a.summary.Set(summarize(result))
	switch {
	case strings.TrimSpace(a.output.Peek()) != "":
		a.outputDir.Set(strings.TrimSpace(a.output.Peek()))
	case a.firstDest != "":
		// No output directory set, so the converted files went beside their
		// sources; open where the first one landed.
		a.outputDir.Set(filepath.Dir(a.firstDest))
	}
}
