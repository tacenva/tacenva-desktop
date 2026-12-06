package backup

import (
	"context"
	"fmt"
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	corebackup "github.com/tacenva/tacenva-core/backup"
	"github.com/tacenva/tacenva-core/entity"
	"github.com/tacenva/tacenva-services/app"
	backuptacenva "github.com/tacenva/tacenva-services/app/backup"
)

const backupPollInterval = time.Second

type Screen struct {
	Content fyne.CanvasObject

	service *backuptacenva.Service
	window  fyne.Window

	initialized bool

	statusLabel    *widget.Label
	statusIcon     *widget.Icon
	checkpointList *widget.List
	emptyLabel     *widget.Label

	startDate *widget.Entry
	endDate   *widget.Entry

	startButton         *widget.Button
	cancelRestoreButton *widget.Button
	backupActivity      *widget.Activity
	listActivity        *widget.Activity

	loadingOverlay  *fyne.Container
	loadingLabel    *widget.Label
	loadingActivity *widget.Activity

	checkpoints []entity.Checkpoint
	listRequest uint64
	deleting    map[string]bool

	pollCancel     context.CancelFunc
	restorePending bool
}

func New(
	window fyne.Window,
	appDeps *app.Deps,
	context *app.Context,
	coreBackupService *corebackup.Service,
) *Screen {
	screen := &Screen{
		window:   window,
		deleting: make(map[string]bool),
	}

	screen.service = backuptacenva.NewService(
		appDeps,
		context,
		coreBackupService,
	)

	return screen
}

// Build initializes the backup screen on its first visit.
func (s *Screen) Build() {
	if s.initialized {
		return
	}

	s.initialized = true
	s.build()
}

func (s *Screen) build() {
	s.statusIcon = widget.NewIcon(theme.InfoIcon())
	s.statusLabel = widget.NewLabel("Checking backup status...")

	s.backupActivity = widget.NewActivity()
	s.backupActivity.Hide()

	s.listActivity = widget.NewActivity()
	s.listActivity.Hide()

	s.emptyLabel = widget.NewLabel("No checkpoints found.")
	s.emptyLabel.Alignment = fyne.TextAlignCenter
	s.emptyLabel.Hide()

	s.loadingActivity = widget.NewActivity()
	s.loadingLabel = widget.NewLabel("Preparing backup...")

	loadingContent := container.NewVBox(
		container.NewCenter(s.loadingActivity),
		widget.NewLabelWithStyle(
			"Please wait",
			fyne.TextAlignCenter,
			fyne.TextStyle{Bold: true},
		),
		container.NewCenter(s.loadingLabel),
	)

	loadingCard := widget.NewCard(
		"",
		"",
		container.NewPadded(loadingContent),
	)

	s.loadingOverlay = container.NewMax(
		canvas.NewRectangle(color.NRGBA{
			R: 0,
			G: 0,
			B: 0,
			A: 120,
		}),
		container.NewCenter(loadingCard),
	)

	s.loadingOverlay.Hide()

	s.checkpointList = widget.NewList(
		func() int {
			return len(s.checkpoints)
		},
		func() fyne.CanvasObject {
			status := widget.NewLabel("")
			createdAt := widget.NewLabel("")

			createdAt.TextStyle = fyne.TextStyle{Italic: true}

			statusCell := container.NewBorder(
				nil, nil, nil, nil, status,
			)

			dateCell := container.NewBorder(
				nil, nil, nil, nil, createdAt,
			)

			restoreButton := widget.NewButtonWithIcon(
				"",
				theme.DocumentSaveIcon(),
				nil,
			)

			deleteButton := widget.NewButtonWithIcon(
				"",
				theme.DeleteIcon(),
				nil,
			)

			actions := container.NewHBox(
				restoreButton,
				deleteButton,
			)

			actionCell := container.NewBorder(
				nil, nil, nil, actions, nil,
			)

			return container.NewGridWithColumns(
				3,
				statusCell,
				dateCell,
				actionCell,
			)
		},
		s.updateCheckpointCell,
	)

	s.startButton = widget.NewButtonWithIcon(
		"Start Backup",
		theme.MediaPlayIcon(),
		s.runBackup,
	)

	s.cancelRestoreButton = widget.NewButtonWithIcon(
		"Cancel Restore",
		theme.CancelIcon(),
		s.cancelRestore,
	)
	s.cancelRestoreButton.Hide()

	s.startDate = widget.NewEntry()
	s.startDate.SetPlaceHolder("Start date (YYYY-MM-DD)")

	s.endDate = widget.NewEntry()
	s.endDate.SetPlaceHolder("End date (YYYY-MM-DD)")

	startDatePicker := widget.NewButtonWithIcon(
		"Select Date",
		theme.CalendarIcon(),
		func() {
			initial := time.Now()

			if parsed, err := time.Parse("2006-01-02", s.startDate.Text); err == nil {
				initial = parsed
			}

			showDatePicker(s.window, initial, func(date time.Time) {
				s.startDate.SetText(date.Format("2006-01-02"))
			})
		},
	)

	endDatePicker := widget.NewButtonWithIcon(
		"Select Date",
		theme.CalendarIcon(),
		func() {
			initial := time.Now()

			if parsed, err := time.Parse("2006-01-02", s.endDate.Text); err == nil {
				initial = parsed
			}

			showDatePicker(s.window, initial, func(date time.Time) {
				s.endDate.SetText(date.Format("2006-01-02"))
			})
		},
	)

	startDateInput := container.NewBorder(
		nil,
		nil,
		nil,
		startDatePicker,
		s.startDate,
	)

	endDateInput := container.NewBorder(
		nil,
		nil,
		nil,
		endDatePicker,
		s.endDate,
	)

	filterButton := widget.NewButtonWithIcon(
		"Filter",
		theme.SearchIcon(),
		s.filterCheckpoints,
	)

	clearFilterButton := widget.NewButton(
		"Clear",
		func() {
			s.startDate.SetText("")
			s.endDate.SetText("")
			s.loadCurrentCheckpoints()
		},
	)

	dateFilter := container.NewBorder(
		nil,
		nil,
		nil,
		container.NewHBox(
			filterButton,
			clearFilterButton,
		),
		container.NewGridWithColumns(
			2,
			startDateInput,
			endDateInput,
		),
	)

	sectionTitle := widget.NewLabelWithStyle(
		"Backup",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	startAction := container.NewHBox(
		s.startButton,
		s.backupActivity,
		s.cancelRestoreButton,
		layout.NewSpacer(),
	)

	statusContent := container.NewHBox(
		s.statusIcon,
		s.statusLabel,
	)

	toolbar := container.NewBorder(
		nil,
		nil,
		statusContent,
		s.listActivity,
		nil,
	)

	statusHeader := widget.NewLabelWithStyle(
		"Status",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	createdAtHeader := widget.NewLabelWithStyle(
		"Created At",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	actionsHeader := widget.NewLabelWithStyle(
		"Actions",
		fyne.TextAlignTrailing,
		fyne.TextStyle{Bold: true},
	)

	listHeader := container.NewGridWithColumns(
		3,
		statusHeader,
		createdAtHeader,
		actionsHeader,
	)

	checkpointContent := container.NewBorder(
		listHeader,
		nil,
		nil,
		nil,
		container.NewStack(
			s.checkpointList,
			s.emptyLabel,
		),
	)

	header := container.NewVBox(
		container.NewPadded(sectionTitle),
		toolbar,
		startAction,
	)

	content := container.NewBorder(
		header,
		dateFilter,
		nil,
		nil,
		checkpointContent,
	)

	s.Content = container.NewStack(
		content,
		s.loadingOverlay,
	)

	s.reload()
}

func (s *Screen) setStatus(status string) {
	normalized := strings.ToLower(status)

	switch {
	case s.isOperationActive(status):
		s.statusIcon.SetResource(theme.WarningIcon())

	case strings.Contains(normalized, "fail"),
		strings.Contains(normalized, "error"),
		strings.Contains(normalized, "unknown"):
		s.statusIcon.SetResource(theme.ErrorIcon())

	case strings.Contains(normalized, "finish"),
		strings.Contains(normalized, "complete"),
		strings.Contains(normalized, "success"),
		strings.Contains(normalized, "restored"),
		strings.Contains(normalized, "cancelled"):
		s.statusIcon.SetResource(theme.ConfirmIcon())

	default:
		s.statusIcon.SetResource(theme.InfoIcon())
	}

	s.statusLabel.SetText(status)
}

func (s *Screen) showBackupLoading(message string) {
	s.loadingLabel.SetText(message)
	s.loadingActivity.Show()
	s.loadingActivity.Start()
	s.loadingOverlay.Show()
	s.loadingOverlay.Refresh()
}

func (s *Screen) hideBackupLoading() {
	s.loadingActivity.Stop()
	s.loadingActivity.Hide()
	s.loadingOverlay.Hide()
}

func (s *Screen) updateCheckpointCell(
	id widget.ListItemID,
	object fyne.CanvasObject,
) {
	if id < 0 || id >= len(s.checkpoints) {
		return
	}

	checkpoint := s.checkpoints[id]

	row, ok := object.(*fyne.Container)
	if !ok || len(row.Objects) < 3 {
		return
	}

	statusCell, ok := row.Objects[0].(*fyne.Container)
	if !ok || len(statusCell.Objects) == 0 {
		return
	}

	dateCell, ok := row.Objects[1].(*fyne.Container)
	if !ok || len(dateCell.Objects) == 0 {
		return
	}

	actionCell, ok := row.Objects[2].(*fyne.Container)
	if !ok || len(actionCell.Objects) == 0 {
		return
	}

	status, ok := statusCell.Objects[0].(*widget.Label)
	if !ok {
		return
	}

	createdAt, ok := dateCell.Objects[0].(*widget.Label)
	if !ok {
		return
	}

	actions, ok := actionCell.Objects[0].(*fyne.Container)
	if !ok || len(actions.Objects) < 2 {
		return
	}

	restoreButton, ok := actions.Objects[0].(*widget.Button)
	if !ok {
		return
	}

	deleteButton, ok := actions.Objects[1].(*widget.Button)
	if !ok {
		return
	}

	status.SetText(checkpoint.Status)

	createdAt.SetText(
		checkpoint.CreatedAt.Local().Format("02 Jan 2006 15:04"),
	)

	active := s.isCheckpointActive(checkpoint.Status)
	deleting := s.deleting[checkpoint.CheckpointName]

	if active || deleting || s.restorePending {
		restoreButton.Disable()
		deleteButton.Disable()
	} else {
		restoreButton.Enable()
		deleteButton.Enable()
	}

	restoreButton.OnTapped = func() {
		s.restoreCheckpoint(checkpoint.CheckpointName)
	}

	deleteButton.OnTapped = func() {
		s.deleteCheckpoint(checkpoint.CheckpointName)
	}

	object.Refresh()
}

func (s *Screen) runBackup() {
	if s.restorePending {
		return
	}

	s.startButton.Disable()
	s.backupActivity.Show()
	s.backupActivity.Start()

	s.setStatus("Starting backup...")
	s.showBackupLoading("Preparing backup...")

	go func() {
		err := s.service.RunBackup()

		fyne.Do(func() {
			s.backupActivity.Stop()
			s.backupActivity.Hide()

			if err != nil {
				s.hideBackupLoading()
				s.startButton.Enable()

				s.setStatus("Backup failed to start")
				dialog.ShowError(err, s.window)
				return
			}

			s.setStatus("Operation status: running")
			s.showBackupLoading("Creating backup...")

			s.loadCurrentCheckpoints()
			s.startStatusPolling()
		})
	}()
}

func (s *Screen) runRestore(checkpointName string) {
	if s.restorePending {
		return
	}

	s.startButton.Disable()

	s.setStatus("Preparing restore...")
	s.showBackupLoading("Preparing restore...")

	go func() {
		err := s.service.RunRestore(checkpointName)

		fyne.Do(func() {
			if err != nil {
				s.hideBackupLoading()
				s.startButton.Enable()

				s.setStatus("Restore preparation failed")
				dialog.ShowError(
					fmt.Errorf(
						"failed to prepare restore: %w",
						err,
					),
					s.window,
				)
				return
			}

			s.restorePending = true
			s.hideBackupLoading()

			s.startButton.Disable()
			s.cancelRestoreButton.Enable()
			s.cancelRestoreButton.Show()

			s.checkpointList.Refresh()

			s.setStatus("Restore pending restart")

			dialog.ShowInformation(
				"Restore Prepared",
				"Restore has been prepared successfully.\n\n"+
					"Close and restart Tacenva to apply the selected checkpoint.",
				s.window,
			)
		})
	}()
}

func (s *Screen) cancelRestore() {
	if !s.restorePending {
		return
	}

	dialog.ShowConfirm(
		"Cancel Restore",
		"Cancel the pending restore? The current data will remain unchanged.",
		func(confirm bool) {
			if !confirm {
				return
			}

			s.cancelRestoreButton.Disable()
			s.startButton.Disable()

			s.showBackupLoading("Cancelling restore...")

			go func() {
				err := s.service.CancelRestore()

				fyne.Do(func() {
					s.hideBackupLoading()

					if err != nil {
						s.cancelRestoreButton.Enable()
						s.startButton.Disable()

						dialog.ShowError(
							fmt.Errorf(
								"failed to cancel restore: %w",
								err,
							),
							s.window,
						)
						return
					}

					s.restorePending = false

					s.cancelRestoreButton.Hide()
					s.startButton.Enable()

					s.setStatus("Restore cancelled")

					s.loadCurrentCheckpoints()

					dialog.ShowInformation(
						"Restore Cancelled",
						"The pending restore has been cancelled successfully.",
						s.window,
					)
				})
			}()
		},
		s.window,
	)
}

func (s *Screen) filterCheckpoints() {
	startDate, endDate, err := s.parseDateFilter()
	if err != nil {
		dialog.ShowError(err, s.window)
		return
	}

	s.loadCheckpoints(startDate, endDate)
}

func (s *Screen) parseDateFilter() (*time.Time, *time.Time, error) {
	var startDate *time.Time
	var endDate *time.Time

	if value := s.startDate.Text; value != "" {
		parsed, err := time.Parse("2006-01-02", value)
		if err != nil {
			return nil, nil, fmt.Errorf(
				"invalid start date, expected YYYY-MM-DD",
			)
		}

		startDate = &parsed
	}

	if value := s.endDate.Text; value != "" {
		parsed, err := time.Parse("2006-01-02", value)
		if err != nil {
			return nil, nil, fmt.Errorf(
				"invalid end date, expected YYYY-MM-DD",
			)
		}

		endDate = &parsed
	}

	if startDate != nil && endDate != nil &&
		startDate.After(*endDate) {
		return nil, nil, fmt.Errorf(
			"start date must not be after end date",
		)
	}

	return startDate, endDate, nil
}

func (s *Screen) reload() {
	go func() {
		status, err := s.service.GetBackupStatus()

		fyne.Do(func() {
			if err != nil {
				s.setStatus("Operation status: Unknown")
				dialog.ShowError(err, s.window)
				return
			}

			s.setStatus(
				fmt.Sprintf("Operation status: %s", status),
			)

			if s.isOperationActive(status) {
				s.showBackupLoading("An operation is currently running...")
				s.startStatusPolling()
			} else {
				s.hideBackupLoading()
				s.stopStatusPolling()
				s.startButton.Enable()
			}
		})
	}()

	s.loadCurrentCheckpoints()
}

func (s *Screen) loadCurrentCheckpoints() {
	startDate, endDate, err := s.parseDateFilter()
	if err != nil {
		startDate = nil
		endDate = nil
	}

	s.loadCheckpoints(startDate, endDate)
}

func (s *Screen) startStatusPolling() {
	if s.pollCancel != nil {
		s.pollCancel()
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.pollCancel = cancel

	s.startButton.Disable()

	go func() {
		ticker := time.NewTicker(backupPollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return

			case <-ticker.C:
				status, err := s.service.GetBackupStatus()

				if err != nil {
					fyne.Do(func() {
						if ctx.Err() != nil {
							return
						}

						s.setStatus(
							fmt.Sprintf(
								"Unable to check operation status: %v",
								err,
							),
						)
					})

					continue
				}

				finished := !s.isOperationActive(status)

				fyne.Do(func() {
					if ctx.Err() != nil {
						return
					}

					s.setStatus(
						fmt.Sprintf("Operation status: %s", status),
					)

					if finished {
						s.hideBackupLoading()
						s.stopStatusPolling()
						s.startButton.Enable()
						s.loadCurrentCheckpoints()
					}
				})

				if finished {
					return
				}
			}
		}
	}()
}

func (s *Screen) stopStatusPolling() {
	if s.pollCancel != nil {
		s.pollCancel()
		s.pollCancel = nil
	}
}

func (s *Screen) isOperationActive(status string) bool {
	return status == entity.StatusPrepare ||
		status == entity.StatusRunning ||
		status == entity.StatusRestoring
}

func (s *Screen) isCheckpointActive(status string) bool {
	return status == entity.StatusPrepare ||
		status == entity.StatusRunning ||
		status == entity.StatusRestoring
}

func (s *Screen) loadCheckpoints(
	startDate *time.Time,
	endDate *time.Time,
) {
	s.listRequest++
	requestID := s.listRequest

	s.listActivity.Show()
	s.listActivity.Start()

	go func() {
		checkpoints, err := s.service.ListCheckpoints(
			startDate,
			endDate,
		)

		fyne.Do(func() {
			if requestID != s.listRequest {
				return
			}

			s.listActivity.Stop()
			s.listActivity.Hide()

			if err != nil {
				dialog.ShowError(
					fmt.Errorf("failed to load checkpoints: %w", err),
					s.window,
				)
				return
			}

			s.checkpoints = checkpoints
			s.checkpointList.UnselectAll()
			s.checkpointList.Refresh()

			if len(checkpoints) == 0 {
				s.emptyLabel.Show()
			} else {
				s.emptyLabel.Hide()
			}
		})
	}()
}

func (s *Screen) restoreCheckpoint(checkpointName string) {
	if s.restorePending {
		return
	}

	dialog.ShowConfirm(
		"Restore Checkpoint",
		fmt.Sprintf(
			"Restore checkpoint \"%s\"? Current data will be replaced.",
			checkpointName,
		),
		func(confirm bool) {
			if !confirm {
				return
			}

			s.runRestore(checkpointName)
		},
		s.window,
	)
}

func (s *Screen) deleteCheckpoint(checkpointName string) {
	if s.restorePending {
		return
	}

	if s.deleting[checkpointName] {
		return
	}

	dialog.ShowConfirm(
		"Delete Checkpoint",
		fmt.Sprintf(
			"Checkpoint \"%s\" and its backup file will be permanently deleted. Continue?",
			checkpointName,
		),
		func(confirm bool) {
			if !confirm || s.deleting[checkpointName] {
				return
			}

			s.deleting[checkpointName] = true
			s.checkpointList.Refresh()

			progress := dialog.NewProgressInfinite(
				"Please wait",
				"Deleting checkpoint...",
				s.window,
			)
			progress.Show()

			go func() {
				err := s.service.DeleteCheckpoint(checkpointName)

				fyne.Do(func() {
					progress.Hide()
					delete(s.deleting, checkpointName)

					if err != nil {
						s.checkpointList.Refresh()
						dialog.ShowError(
							fmt.Errorf(
								"failed to delete checkpoint: %w",
								err,
							),
							s.window,
						)
						return
					}

					dialog.ShowInformation(
						"Success",
						"Checkpoint successfully deleted.",
						s.window,
					)

					s.loadCurrentCheckpoints()
				})
			}()
		},
		s.window,
	)
}

func showDatePicker(
	parent fyne.Window,
	initial time.Time,
	onSelect func(time.Time),
) {
	month := time.Date(
		initial.Year(),
		initial.Month(),
		1,
		0, 0, 0, 0,
		time.Local,
	)

	var dateDialog dialog.Dialog

	title := widget.NewLabel("")
	title.Alignment = fyne.TextAlignCenter

	calendar := container.NewGridWithColumns(7)

	renderCalendar := func() {
		title.SetText(month.Format("January 2006"))

		objects := make([]fyne.CanvasObject, 0, 49)

		weekdays := []string{
			"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun",
		}

		for _, day := range weekdays {
			label := widget.NewLabel(day)
			label.Alignment = fyne.TextAlignCenter
			objects = append(objects, label)
		}

		firstWeekday := (int(month.Weekday()) + 6) % 7

		daysInMonth := time.Date(
			month.Year(),
			month.Month()+1,
			0,
			0, 0, 0, 0,
			time.Local,
		).Day()

		for i := 0; i < 42; i++ {
			day := i - firstWeekday + 1

			if day < 1 || day > daysInMonth {
				objects = append(objects, widget.NewLabel(""))
				continue
			}

			selectedDay := day
			selectedMonth := month

			button := widget.NewButton(
				fmt.Sprintf("%d", selectedDay),
				func() {
					selected := time.Date(
						selectedMonth.Year(),
						selectedMonth.Month(),
						selectedDay,
						0, 0, 0, 0,
						time.Local,
					)

					dateDialog.Hide()
					onSelect(selected)
				},
			)

			objects = append(objects, button)
		}

		calendar.Objects = objects
		calendar.Refresh()
	}

	previousButton := widget.NewButtonWithIcon(
		"",
		theme.NavigateBackIcon(),
		func() {
			month = month.AddDate(0, -1, 0)
			renderCalendar()
		},
	)

	nextButton := widget.NewButtonWithIcon(
		"",
		theme.NavigateNextIcon(),
		func() {
			month = month.AddDate(0, 1, 0)
			renderCalendar()
		},
	)

	navigation := container.NewBorder(
		nil,
		nil,
		previousButton,
		nextButton,
		title,
	)

	content := container.NewVBox(
		navigation,
		calendar,
	)

	dateDialog = dialog.NewCustom(
		"Select Date",
		"Cancel",
		content,
		parent,
	)

	dateDialog.Resize(fyne.NewSize(350, 380))

	renderCalendar()
	dateDialog.Show()
}
