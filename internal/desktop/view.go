package desktop

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/chilfish/ncmconverter/internal/app"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The window's geometry: a sidebar beside the content, under an inset title
// bar that the view draws itself.
const (
	titleBarHeight = 52
	sidebarWidth   = 216
	contentMaxW    = 680
)

// The sections the sidebar chooses between.
const (
	sectionQueue   = "queue"
	sectionOptions = "options"
	sectionLog     = "log"
)

// The icons, parsed from inline SVGs so the app ships no asset files. Their
// shapes are stroked in the text color, as the bundled icon sets are, so an
// icon takes the color of what it is in.
var (
	iconQueue   = icon(`<path d="M3 4.5h10M3 8h10M3 11.5h6"/>`)
	iconOptions = icon(`<path d="M3.5 5h9M3.5 11h9"/><circle cx="6" cy="5" r="1.7"/><circle cx="10" cy="11" r="1.7"/>`)
	iconLog     = icon(`<rect x="2.5" y="3" width="11" height="10" rx="2"/><path d="M5 6.5h6M5 9.5h4"/>`)
	iconEmpty   = icon(`<path d="M2.5 9.5 4.6 4h6.8l2.1 5.5v3h-11z"/><path d="M2.5 9.5h3l.8 1.6h3.4l.8-1.6h3"/>`)

	// The marks a queued source shows: waiting, done, and something to look at.
	iconWaiting = icon(`<circle cx="8" cy="8" r="5.6"/>`)
	iconDone    = icon(`<circle cx="8" cy="8" r="6"/><path d="M5.5 8.2 7.2 9.9l3.3-3.6"/>`)
	iconAlert   = icon(`<circle cx="8" cy="8" r="6"/><path d="M8 5.2v3.6M8 11h.01"/>`)
)

// icon parses one inline SVG.
func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" ` +
			`stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round">` +
			shapes + `</svg>`))
}

// Styles shared by the window's own elements, made once so that every element
// given one shares its one decoded layer.
var (
	// windowRow lays the sidebar beside the content, both stretched.
	windowRow = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))

	// sidebarColumn holds the section list under the band the window controls
	// take, pinned at the sidebar's width.
	sidebarColumn = s.Of(s.Width(sidebarWidth), s.NoShrink(true), s.Direction(s.Vertical))

	// paneColumn is the content beside the sidebar: it takes the rest of the
	// width, never below zero.
	paneColumn = s.Of(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical))

	// contentColumn centers a page of options in the pane, at a readable width.
	contentColumn = s.Of(s.Direction(s.Vertical), s.Gap(16), s.MaxWidth(contentMaxW))

	// queueColumn holds the queue's actions, its status card and its list.
	queueColumn = s.Of(s.Direction(s.Vertical), s.Grow(1), s.Gap(12))

	// logColumn holds the log's list and its count.
	logColumn = s.Of(s.Direction(s.Vertical), s.Grow(1), s.Gap(8))

	// muted12 is quiet text beside a value.
	muted12 = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))

	// titleText names the section in the title bar.
	titleText = s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))

	// statusCard is the run at a glance: a quiet surface with a border.
	statusCard = s.Of(
		s.Direction(s.Vertical),
		s.Padding(12),
		s.Gap(8),
		s.Radius(8),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)

	// dropHint is the empty queue's target: a dashed box centered in the pane.
	dropHint = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(8),
		s.Radius(8),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.BorderStyle(s.Dashed),
	)

	// dropHintOver is the target while files are dragged over it.
	dropHintOver = s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.06)))

	// rowBase lays out one line of the queue or the log.
	rowBase = s.Of(s.Direction(s.Horizontal), s.Padding(6, 10), s.Gap(8), s.Align(s.Center), s.Radius(6))

	// rowHover is the quiet background a hovered row shows.
	rowHover = s.Of(s.Hover(s.Background(s.Palette.SurfaceHover)), ui.Animate(&ui.Transition{
		Colors:    true,
		Animation: ui.Animation{Duration: 120 * time.Millisecond},
	}))

	// rowGap is a small column inside a row, for a path over its details.
	rowGap = s.Of(s.Direction(s.Vertical), s.Grow(1), s.Gap(2))

	// markBox sizes the mark before a queued source.
	markBox = s.Of(s.Width(16), s.Height(16), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))

	// icon15 sizes an inline icon.
	icon15 = s.Of(s.Width(15), s.Height(15))

	// icon28 sizes the empty state's icon.
	icon28 = s.Of(s.Width(28), s.Height(28))

	// emptyState centers an empty pane's icon and message.
	emptyState = s.Of(s.Direction(s.Vertical), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))

	// actionsRow is the queue's buttons, with a spacer before the last.
	actionsRow = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))

	// statsRow is the count under the queue, quiet and small.
	statsRow = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))

	// titleBarRow is the bar under the window controls: it drags the window.
	titleBarRow = s.Of(s.Direction(s.Horizontal), s.Height(titleBarHeight), s.NoShrink(true), s.Align(s.Center), s.Gap(8))

	// optionsPage is the padding around the options.
	optionsPage = s.Of(s.Direction(s.Vertical), s.Padding(20, 24), s.Gap(16), s.MaxWidth(contentMaxW))

	// queuePage is the padding around the queue.
	queuePage = s.Of(s.Direction(s.Vertical), s.Padding(16, 20), s.Gap(12))

	// logPage is the padding around the log.
	logPage = s.Of(s.Direction(s.Vertical), s.Padding(16, 20), s.Gap(8))
)

// statusStyle colors the mark and the label of a queued source.
func statusStyle(kind int) s.Attr {
	switch kind {
	case kindActive:
		return s.TextColor(s.Palette.Accent)
	case kindDone:
		return s.TextColor(s.Palette.Success)
	case kindFailed, kindInvalid:
		return s.TextColor(s.Palette.Danger)
	default:
		return s.TextColor(s.Palette.TextMuted)
	}
}

// runState names a run that ended, and the color it shows.
func runState(result Result, fault bool) (string, s.Color) {
	switch {
	case fault:
		return "运行失败", s.Palette.Danger
	case result.Canceled:
		return "已取消", s.Palette.Warning
	case result.Failed > 0:
		return fmt.Sprintf("完成 · %d 个失败", result.Failed), s.Palette.Danger
	case result.DryRun:
		return "试运行完成", s.Palette.TextMuted
	default:
		return "已完成", s.Palette.Success
	}
}

// view builds the window from the state, once.
//
// It is the window's Content: it runs on the main thread when the window
// opens, and its elements follow the app's signals from then on.
func (a *App) view() {
	c := ui.Current()
	a.tune(c)
	// Toasts are asked for by name, from handlers, once the view exists.
	a.toastFn = func(message string) { c.Toast(message) }

	// The menu's shortcut, kept while the window shows.
	ui.Shortcut(ui.Cmd, ui.KeyEnter, a.start)

	// The window's material shows wherever the view draws no background: the
	// root draws none then, and neither does the sidebar.
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))
	bar := c.TitleBar()
	ui.Row().Style(windowRow).Children(func() {
		a.sidebar(vibrant)
		a.pane(bar)
	})
}

// tune makes the default themes rounder, closer to the desktop's own apps.
// Everything else keeps following the system: the appearance, the accent
// color, the text size and the contrast, read again as they change.
func (a *App) tune(c *ui.Context) {
	ui.Effect(func() {
		prefs := c.Preferences()
		light := *ui.LightTheme()
		light.Radius = 8
		light = *light.WithPreferences(prefs)
		dark := *ui.DarkTheme()
		dark.Radius = 8
		dark = *dark.WithPreferences(prefs)
		c.SetThemes(&light, &dark)
	})
}

// sidebar is the source list choosing the section, over the window's material.
func (a *App) sidebar(vibrant ui.Reader[bool]) {
	side := ui.Column().Style(sidebarColumn)
	// On platforms without the window's material the sidebar draws a
	// background of its own, so it does not read as the pane's.
	side.Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Background(s.Palette.Surface)
	}))
	side.Children(func() {
		// The band the window controls take, which also drags the window.
		ui.Box().Style(s.Height(titleBarHeight), s.NoShrink(true)).DragWindow()
		ui.Sidebar(a.section, func() {
			ui.SidebarItem(sectionQueue, iconQueue, "转换队列").Children(func() {
				ui.Show(func() bool { return len(a.queue.Get()) > 0 }, func() {
					ui.Badge(func() string { return strconv.Itoa(len(a.queue.Get())) })
				})
			})
			ui.SidebarItem(sectionOptions, iconOptions, "选项")
			ui.SidebarItem(sectionLog, iconLog, "日志").Children(func() {
				ui.Show(func() bool { return len(a.logs.Get()) > 0 }, func() {
					ui.Badge(func() string { return strconv.Itoa(len(a.logs.Get())) })
				})
			})
		}).Style(s.Grow(1)).Style(s.Dynamic(func() s.Attr {
			if vibrant.Get() {
				return s.Background(s.Transparent)
			}
			return s.Attr{}
		})).Label("导航")
	})
}

// pane is the section chosen, under the title bar holding its actions.
func (a *App) pane(bar ui.Reader[ui.TitleBar]) {
	pane := ui.Column().Style(paneColumn).Style(s.Background(s.Palette.Background))
	pane.Children(func() {
		a.titleBar(bar)
		ui.Divider()
		ui.DynamicOn(func() string { return a.section.Get() }, func(section string) {
			switch section {
			case sectionOptions:
				ui.ScrollView().Style(s.Grow(1)).Children(func() {
					ui.Column().Style(optionsPage).Children(func() { a.optionsBody() })
				})
			case sectionLog:
				a.logBody()
			default:
				a.queueBody()
			}
		})
	})
}

// titleBar names the section, shows where the run is, and holds its actions.
// It drags the window by its empty room, and keeps clear of the window
// controls.
func (a *App) titleBar(bar ui.Reader[ui.TitleBar]) {
	ui.Row().Style(titleBarRow).Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		return s.Padding(0, b.Right+16, 0, b.Left+16)
	})).DragWindow().Children(func() {
		ui.Text(func() string { return sectionTitle(a.section.Get()) }).Style(titleText)
		// The state of the run stays visible from every section.
		ui.Show(func() bool { return a.hasRun.Get() }, func() {
			ui.Show(func() bool { return a.running.Get() }, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner().Label("转换中")
					ui.Textf("%d / %d", a.done, a.planned).Style(muted12)
					ui.Button("取消").OnClick(a.cancel)
				})
			}, func() {
				ui.Text(func() string {
					label, _ := runState(a.counts.Get(), a.fault.Get() != "")
					return label
				}).Style(s.Dynamic(func() s.Attr {
					_, color := runState(a.counts.Get(), a.fault.Get() != "")
					return s.Of(
						s.Padding(2, 8),
						s.Radius(6),
						s.Background(color.Alpha(0.15)),
						s.TextColor(color),
						s.FontSize(12),
					)
				}))
			})
		})
		ui.PrimaryButton("开始转换").
			Disabled(func() bool { return a.running.Get() || len(a.queue.Get()) == 0 }).
			OnClick(a.start)
	})
}

// queueBody is the inputs to convert, and how the run is going with them.
func (a *App) queueBody() {
	ui.Column().Style(queuePage, s.Grow(1)).Children(func() {
		ui.Row().Style(actionsRow).Children(func() {
			ui.Button("添加文件…").Disabled(func() bool { return a.running.Get() }).OnClick(a.pickFiles)
			ui.Button("添加文件夹…").Disabled(func() bool { return a.running.Get() }).OnClick(a.pickDirectory)
			ui.Spacer()
			ui.Button("清空").
				Disabled(func() bool { return a.running.Get() || len(a.queue.Get()) == 0 }).
				OnClick(a.clearQueue)
		})
		ui.Show(func() bool { return a.hasRun.Get() }, func() { a.statusCardBody() })
		ui.Show(func() bool { return len(a.queue.Get()) == 0 }, func() {
			a.dropZone()
		}, func() {
			a.queueRows()
		})
		ui.Row().Style(statsRow).Children(func() {
			ui.Show(func() bool { return a.stats.Get() != "" }, func() {
				ui.Text(a.stats).Style(muted12)
			})
			ui.Spacer()
			ui.Show(func() bool { return !a.hasRun.Get() }, func() {
				ui.Text(a.summary).Style(muted12, s.SingleLine(true))
			})
		})
	})
}

// statusCardBody is the run at a glance: how far along, what came of it, and
// where the results are. It stays up after the run, so the outcome is not lost
// when the log scrolls.
func (a *App) statusCardBody() {
	ui.Column().Style(statusCard).Children(func() {
		ui.Show(func() bool { return a.running.Get() }, func() {
			ui.ProgressBar(func() float64 { return a.progressValue() }).Label("转换进度")
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
			a.pill("已转换", func() int { return a.counts.Get().Converted }, s.Palette.Success)
			a.pill("已跳过", func() int { return a.counts.Get().Skipped }, s.Palette.Warning)
			a.pill("失败", func() int { return a.counts.Get().Failed }, s.Palette.Danger)
			ui.Spacer()
			ui.Show(func() bool { return a.summary.Get() != "" }, func() {
				ui.Text(a.summary).Style(muted12, s.SingleLine(true))
			})
			ui.Show(func() bool { return !a.running.Get() && !a.counts.Get().DryRun }, func() {
				ui.Button("打开输出目录").
					Disabled(func() bool { return a.outputDir.Get() == "" }).
					OnClick(a.openOutput)
			})
		})
		ui.Show(func() bool { return a.fault.Get() != "" }, func() {
			ui.Text(a.fault).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Selectable()
		})
	})
}

// pill is one outcome of the run, tinted when it happened and quiet when it did
// not, so the counts that matter stand out.
func (a *App) pill(label string, count func() int, color s.Color) {
	ui.Text(func() string { return fmt.Sprintf("%s %d", label, count()) }).Style(s.Dynamic(func() s.Attr {
		if count() == 0 {
			return s.Of(
				s.Padding(2, 8),
				s.Radius(6),
				s.Background(s.Palette.TextMuted.Alpha(0.12)),
				s.TextColor(s.Palette.TextMuted),
				s.FontSize(12),
			)
		}
		return s.Of(
			s.Padding(2, 8),
			s.Radius(6),
			s.Background(color.Alpha(0.15)),
			s.TextColor(color),
			s.FontSize(12),
		)
	}))
}

// dropZone is the empty-queue hint, and takes files dragged onto it.
func (a *App) dropZone() {
	over := ui.NewSignal(false)
	zone := ui.Column().Style(dropHint, s.Grow(1)).Style(s.Dynamic(func() s.Attr {
		if over.Get() {
			return dropHintOver
		}
		return s.Attr{}
	}))
	zone.OnFileDragOver(func(in bool) { over.Set(in) })
	zone.OnFileDrop(func(files []string) { a.addPaths(files) })
	zone.Children(func() {
		ui.Icon(iconEmpty).Style(icon28, s.TextColor(s.Palette.TextMuted))
		ui.Text("把 .ncm 文件或文件夹拖进窗口").Style(s.TextColor(s.Palette.TextMuted))
		ui.Text("或点上面的按钮添加").Style(muted12)
	})
}

// queueRows lists the queued sources, each with where it is in the run.
func (a *App) queueRows() {
	ui.List(a.queue, func(entry *queueEntry) string { return entry.path }, func(entry *queueEntry, _ ui.ListRow) {
		a.queueRow(entry)
	}).Style(s.Grow(1)).RowLabel(func(entry *queueEntry) string { return entry.path }).Label("转换队列")
}

// queueRow is one queued source: its mark, its path, where the run is with it,
// and a button that takes it off the queue.
func (a *App) queueRow(entry *queueEntry) {
	progress := entry.progress
	label := ui.NewMemo(func() string {
		text, _ := statusOf(progress.Get(), a.dryRun.Get())
		return text
	})
	kind := ui.NewMemo(func() int {
		_, k := statusOf(progress.Get(), a.dryRun.Get())
		return k
	})
	el := ui.Row().Style(rowBase, rowHover)
	el.ContextMenu(func(m *ui.Menu) {
		m.Item("移除").Disabled(a.running.Get()).OnClick(func() { a.removePath(entry.path) })
	})
	el.Children(func() {
		ui.Box().Style(markBox).Children(func() {
			ui.Show(func() bool { return kind.Get() == kindActive }, func() {
				ui.Spinner().Label("转换中")
			}, func() {
				ui.Icon(func() *ui.SVG { return statusIcon(kind.Get()) }).Style(icon15,
					s.Dynamic(func() s.Attr { return statusStyle(kind.Get()) }))
			})
		})
		ui.Text(entry.path).Style(s.SingleLine(true), s.Grow(1)).Tooltip(entry.path)
		ui.Text(label).Style(s.FontSize(12), s.SingleLine(true),
			s.Dynamic(func() s.Attr { return statusStyle(kind.Get()) }))
		ui.Button("移除").Disabled(func() bool { return a.running.Get() }).OnClick(func() { a.removePath(entry.path) })
	})
}

// optionsBody is the options of a run, as a native form.
func (a *App) optionsBody() {
	// Disabled while a run is in flight, so they cannot change under it.
	ui.Fieldset("转换选项", func() {
		ui.Form(func() {
			ui.Field("输出目录", func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
					ui.TextInput(a.output).Placeholder("留空则与源文件同目录").Style(s.Grow(1))
					ui.Button("选择…").OnClick(a.pickOutput)
				})
			})
			ui.Field("命名模板", func() {
				ui.TextInput(a.template).Placeholder("{artist} - {title}")
			}).Description("{name} {title} {artist} {album} {id} {format}")
			ui.Field("目录层级 depth", func() {
				ui.NumberInput(a.depth, 0, 99, 1).OnChange(a.refreshStats)
			})
			ui.Field("并发数 threads", func() {
				ui.NumberInput(a.threads, 1, 64, 1)
			})
			ui.Field("写入标签与封面", func() { ui.Switch(a.tag, "") })
			ui.Field("跳过已存在的文件", func() { ui.Switch(a.skipExisting, "") })
			ui.Field("试运行（只列出，不写入）", func() { ui.Switch(a.dryRun, "") })
		})
	}).Disabled(func() bool { return a.running.Get() })
}

// logBody is what each container did, following its end as the run goes.
func (a *App) logBody() {
	ui.Column().Style(logPage, s.Grow(1)).Children(func() {
		ui.Show(func() bool { return len(a.logs.Get()) == 0 }, func() {
			ui.Column().Style(emptyState).Children(func() {
				ui.Icon(iconLog).Style(icon28, s.TextColor(s.Palette.TextMuted))
				ui.Text("还没有记录。").Style(s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			ui.Column().Style(logColumn).Children(func() {
				ui.List(a.logs, func(report Report) int { return reportKey(report) }, a.logRow).
					Style(s.Grow(1)).
					FollowEnd().
					Label("日志")
				ui.Text(func() string { return fmt.Sprintf("%d 条", len(a.logs.Get())) }).Style(muted12)
			})
		})
	})
}

// logRow is one line of the log: the outcome in a tinted pill, and where the
// file went.
func (a *App) logRow(report Report, row ui.ListRow) {
	color := outcomeColor(report.Outcome)
	ui.Row().Style(rowBase).Children(func() {
		ui.Text(outcomeLabel(report.Outcome)).Style(s.Dynamic(func() s.Attr {
			return s.Of(
				s.Padding(2, 8),
				s.Radius(6),
				s.Background(color.Alpha(0.15)),
				s.TextColor(color),
				s.FontSize(12),
			)
		}))
		ui.Column().Style(rowGap).Children(func() {
			text := report.Source
			if report.Dest != "" {
				text = report.Source + " → " + report.Dest
			}
			ui.Text(text).Style(s.FontSize(12), s.SingleLine(true)).Selectable().Tooltip(text)
			if report.Err != "" {
				ui.Text(report.Err).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
			}
		})
	})
}

// reportKey is a report's identity in the log, so a row keeps its place as
// later reports arrive.
func reportKey(report Report) int { return report.Seq }

// sectionTitle is what the title bar and the sidebar call a section.
func sectionTitle(section string) string {
	switch section {
	case sectionOptions:
		return "选项"
	case sectionLog:
		return "日志"
	default:
		return "转换队列"
	}
}

// statusIcon is the mark before a source that is not being converted now.
func statusIcon(kind int) *ui.SVG {
	switch kind {
	case kindDone:
		return iconDone
	case kindFailed, kindInvalid:
		return iconAlert
	case kindEmpty:
		return iconEmpty
	default:
		return iconWaiting
	}
}

// progressValue is what the progress bar fills to: a negative value shows
// activity of unknown length, before the work to do is known.
func (a *App) progressValue() float64 {
	planned := a.planned.Get()
	if planned <= 0 {
		return -1
	}
	return min(a.progress.Get(), 1)
}

// outcomeLabel is how each outcome of a run reads on screen.
func outcomeLabel(outcome string) string {
	switch outcome {
	case string(app.OutcomePlanned):
		return "将转换"
	case string(app.OutcomeConverted):
		return "已转换"
	case string(app.OutcomeSkipped):
		return "已跳过"
	case string(app.OutcomeFailed):
		return "失败"
	default:
		return outcome
	}
}

// outcomeColor colors an outcome's badge.
func outcomeColor(outcome string) s.Color {
	switch outcome {
	case string(app.OutcomeConverted):
		return s.Palette.Success
	case string(app.OutcomeSkipped):
		return s.Palette.Warning
	case string(app.OutcomeFailed):
		return s.Palette.Danger
	default:
		return s.Palette.TextMuted
	}
}

// summarize describes a finished run, beside the counts the card already shows.
func summarize(result Result) string {
	parts := []string{
		fmt.Sprintf("共 %d 个", result.Total),
		fmt.Sprintf("%.1fs", float64(result.DurationMs)/1000),
	}
	if result.DryRun {
		parts = append(parts, "试运行")
	}
	if result.Canceled {
		parts = append(parts, "已取消")
	}
	return strings.Join(parts, " · ")
}

// progressSummary describes a run in flight.
func progressSummary(done, planned int) string {
	return fmt.Sprintf("转换中… %d / %d", done, planned)
}
