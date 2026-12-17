package environment

import (
	"fmt"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tacenva/tacvars-core/servicerecord"
)

const localEnvironmentID = "local"

type Environment struct {
	ID   string
	Name string
}

type Screen struct {
	window fyne.Window
	onBack func()
	onSave func([]servicerecord.LocalItem) error

	content          *fyne.Container
	table            *fyne.Container
	searchEntry      *widget.Entry
	saveButton       *widget.Button
	selectionActions *fyne.Container
	selectAllButton  *widget.Check

	environments []Environment
	items        []servicerecord.LocalItem
	selected     []string
	rows         []*variableRow
	selectedRows map[*variableRow]bool
	dirty        bool
	isRemote     bool

	rowBackgrounds map[*variableRow]*canvas.Rectangle
	dropIndicators []*canvas.Rectangle
	draggedRow     *variableRow
	dragTarget     int
}

func NewScreenWithEnvironments(
	window fyne.Window,
	environments []Environment,
	isRemote bool,
	onBack func(),
) *Screen {
	normalized := make([]Environment, 0, len(environments)+1)

	for _, env := range environments {
		if env.ID != localEnvironmentID {
			normalized = append(normalized, env)
		}
	}

	normalized = append(normalized, Environment{
		ID:   localEnvironmentID,
		Name: "Local",
	})

	screen := &Screen{
		window:       window,
		onBack:       onBack,
		content:      container.NewMax(),
		environments: normalized,
		items:        []servicerecord.LocalItem{},
		selectedRows: make(map[*variableRow]bool),
		isRemote:     isRemote,
	}

	for _, env := range normalized {
		if env.ID != localEnvironmentID {
			screen.selected = []string{env.ID}
			break
		}
	}

	return screen
}

func (s *Screen) SetItems(items []servicerecord.LocalItem) {
	s.items = cloneItems(items)
	s.rows = nil
}

func (s *Screen) SetOnSave(fn func([]servicerecord.LocalItem) error) {
	s.onSave = fn
}

func (s *Screen) Content() fyne.CanvasObject {
	return s.content
}

func (s *Screen) Show() {
	s.showVariables()
}

func (s *Screen) visibleEnvironmentIDs() []string {
	ids := make([]string, 0, len(s.selected)+1)

	for _, id := range s.selected {
		if id != localEnvironmentID {
			ids = append(ids, id)
		}
	}

	return append(ids, localEnvironmentID)
}

func (s *Screen) selectedEnvironmentNames() string {
	names := make([]string, 0, len(s.selected)+1)

	for _, id := range s.visibleEnvironmentIDs() {
		names = append(names, s.environmentName(id))
	}

	return strings.Join(names, " · ")
}

func (s *Screen) showEnvironmentPicker() {
	selected := make(map[string]bool)

	for _, id := range s.selected {
		selected[id] = true
	}

	checks := make(map[string]*widget.Check)
	list := container.NewVBox()
	countLabel := widget.NewLabel("0 of 2 environments selected")

	updateSelection := func() {
		count := 0

		for _, checked := range selected {
			if checked {
				count++
			}
		}

		for id, check := range checks {
			if !selected[id] && count >= 2 {
				check.Disable()
			} else {
				check.Enable()
			}
		}

		countLabel.SetText(
			fmt.Sprintf("%d of 2 environments selected", count),
		)
	}

	for _, env := range s.environments {
		if env.ID == localEnvironmentID {
			continue
		}

		env := env
		check := widget.NewCheck(env.Name, nil)

		check.OnChanged = func(checked bool) {
			if checked {
				count := 0

				for _, value := range selected {
					if value {
						count++
					}
				}

				if count >= 2 {
					check.SetChecked(false)
					return
				}
			}

			selected[env.ID] = checked
			updateSelection()
		}

		check.SetChecked(selected[env.ID])
		checks[env.ID] = check

		list.Add(container.NewGridWrap(
			fyne.NewSize(360, 48),
			check,
		))
	}

	updateSelection()

	description := widget.NewLabel(
		"Select up to two environments. Local is always displayed.",
	)
	description.Wrapping = fyne.TextWrapWord

	content := container.NewVBox(
		description,
		list,
		countLabel,
	)

	d := dialog.NewCustomConfirm(
		"Select Environments",
		"Continue",
		"Cancel",
		content,
		func(ok bool) {
			if !ok {
				return
			}

			newSelected := make([]string, 0, 2)

			for _, env := range s.environments {
				if env.ID != localEnvironmentID && selected[env.ID] {
					newSelected = append(newSelected, env.ID)
				}
			}

			s.syncRowsToItems()
			s.selected = newSelected
			s.showVariables()
		},
		s.window,
	)

	d.Resize(fyne.NewSize(440, 300))
	d.Show()
}

func (s *Screen) requestBack() {
	if s.onBack == nil {
		return
	}

	if !s.hasChanges() {
		s.onBack()
		return
	}

	dialog.ShowConfirm(
		"Discard Changes?",
		"Going back will discard all unsaved changes. Are you sure?",
		func(confirm bool) {
			if confirm && s.onBack != nil {
				s.onBack()
			}
		},
		s.window,
	)
}

func (s *Screen) showVariables() {
	backButton := widget.NewButtonWithIcon(
		"",
		theme.NavigateBackIcon(),
		s.requestBack,
	)

	title := widget.NewLabelWithStyle(
		"Variables",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	changeButton := widget.NewButton(
		"Show Environments",
		s.showEnvironmentPicker,
	)

	header := container.NewBorder(
		nil,
		nil,
		container.NewHBox(backButton, title),
		changeButton,
	)

	selectedLabel := widget.NewLabel(s.selectedEnvironmentNames())
	selectedLabel.TextStyle = fyne.TextStyle{Italic: true}

	if s.rows == nil {
		s.initializeRows()
	} else {
		s.ensureVisibleEnvironmentEntries()
	}

	s.searchEntry = widget.NewEntry()
	s.searchEntry.SetPlaceHolder("Search variables")
	s.searchEntry.OnChanged = func(string) {
		s.buildTable()
	}

	searchButton := widget.NewButtonWithIcon(
		"",
		theme.SearchIcon(),
		func() {
			s.window.Canvas().Focus(s.searchEntry)
		},
	)
	searchButton.Importance = widget.LowImportance

	s.selectionActions = container.NewHBox()

	var environmentActions fyne.CanvasObject

	if s.isRemote {
		syncButton := widget.NewButtonWithIcon(
			"Sync",
			theme.ViewRefreshIcon(),
			func() {},
		)
		syncButton.Importance = widget.LowImportance
		environmentActions = syncButton
	} else {
		reloadButton := widget.NewButtonWithIcon(
			"Reload",
			theme.ViewRefreshIcon(),
			func() {},
		)
		environmentActions = reloadButton
	}

	envFileButton := widget.NewButtonWithIcon(
		"Env File",
		theme.FileIcon(),
		s.showEnvActions,
	)
	envFileButton.Importance = widget.LowImportance

	searchRow := container.NewBorder(
		nil,
		nil,
		searchButton,
		container.NewHBox(environmentActions, envFileButton),
		s.searchEntry,
	)

	toolbar := container.NewVBox(
		searchRow,
		container.NewPadded(s.selectionActions),
	)

	s.table = container.NewVBox()
	s.selectAllButton = nil
	s.buildTable()

	s.saveButton = widget.NewButton("Save Changes", s.saveChanges)
	s.saveButton.Importance = widget.HighImportance

	if s.dirty {
		s.saveButton.Enable()
	} else {
		s.saveButton.Disable()
	}

	footer := container.NewHBox(
		layout.NewSpacer(),
		s.saveButton,
	)

	body := container.NewBorder(
		container.NewVBox(
			selectedLabel,
			toolbar,
			widget.NewSeparator(),
		),
		container.NewVBox(
			widget.NewSeparator(),
			footer,
		),
		nil,
		nil,
		container.NewVScroll(s.table),
	)

	s.content.Objects = []fyne.CanvasObject{
		container.NewBorder(header, nil, nil, nil, body),
	}

	s.content.Refresh()
}

func (s *Screen) initializeRows() {
	s.rows = make([]*variableRow, 0, len(s.items)+1)
	s.selectedRows = make(map[*variableRow]bool)

	items := cloneItems(s.items)

	sort.SliceStable(items, func(i, j int) bool {
		if itemOrder(items[i]) == itemOrder(items[j]) {
			return items[i].Name < items[j].Name
		}

		return itemOrder(items[i]) < itemOrder(items[j])
	})

	for _, item := range items {
		s.rows = append(s.rows, s.newRow(item, false))
	}

	s.rows = append(
		s.rows,
		s.newRow(servicerecord.LocalItem{}, true),
	)
}

func (s *Screen) showEnvActions() {
	options := make([]string, 0, len(s.environments))
	environmentIDs := make(map[string]string)

	for _, env := range s.environments {
		options = append(options, env.Name)
		environmentIDs[env.Name] = env.ID
	}

	if len(options) == 0 {
		return
	}

	selectedName := options[0]

	for _, env := range s.environments {
		if len(s.selected) > 0 && env.ID == s.selected[0] {
			selectedName = env.Name
			break
		}
	}

	environmentSelect := widget.NewSelect(options, func(value string) {
		selectedName = value
	})
	environmentSelect.SetSelected(selectedName)

	var envDialog dialog.Dialog

	importButton := widget.NewButtonWithIcon(
		"Import",
		theme.UploadIcon(),
		func() {
			id, exists := environmentIDs[selectedName]
			if !exists {
				return
			}

			envDialog.Hide()
			s.importEnv(id)
		},
	)
	importButton.Importance = widget.HighImportance

	exportButton := widget.NewButtonWithIcon(
		"Export",
		theme.DownloadIcon(),
		func() {
			id, exists := environmentIDs[selectedName]
			if !exists {
				return
			}

			envDialog.Hide()
			s.exportEnv(id)
		},
	)
	exportButton.Importance = widget.LowImportance

	content := container.NewVBox(
		widget.NewLabel("Target Environment"),
		environmentSelect,
		container.NewGridWrap(fyne.NewSize(1, 4)),
		container.NewGridWithColumns(2, importButton, exportButton),
	)

	wideContent := container.NewGridWrap(
		fyne.NewSize(420, 220),
		container.NewPadded(content),
	)

	envDialog = dialog.NewCustom(
		"Environment File",
		"Close",
		wideContent,
		s.window,
	)

	envDialog.Show()
}
