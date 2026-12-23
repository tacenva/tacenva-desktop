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

	"github.com/tacenva/tacenva-desktop/internal/ui/loading"
	"github.com/tacenva/tacenva-services/app"
	"github.com/tacenva/tacenva-services/app/environmentrecord"
	"github.com/tacenva/tacvars-core/environmentkey"
	"github.com/tacenva/tacvars-core/environmentvalue"
)

type Environment struct {
	ID           string
	Name         string
	UnwrappedKey []byte
}

type SelectedService struct {
	ID           string
	UnwrappedKey []byte
}

type Screen struct {
	window          fyne.Window
	onBack          func()
	service         *environmentrecord.Service
	selectedService SelectedService

	root             *fyne.Container
	content          *fyne.Container
	table            *fyne.Container
	searchEntry      *widget.Entry
	saveButton       *widget.Button
	selectionActions *fyne.Container
	selectAllButton  *widget.Check

	environments []Environment
	items        []environmentrecord.EnvironmentRecord
	selected     []string
	rows         []*variableRow
	selectedRows map[*variableRow]bool
	dirty        bool
	isRemote     bool

	rowBackgrounds map[*variableRow]*canvas.Rectangle
	dropIndicators []*canvas.Rectangle
	draggedRow     *variableRow
	dragTarget     int

	loadingView *loading.View
}

func NewScreenWithEnvironments(
	window fyne.Window,
	appDeps *app.Deps,
	context *app.Context,
	masterKey string,
	selectedService SelectedService,
	environments []Environment,
	environmentkeyService *environmentkey.LocalService,
	environmentvalueService *environmentvalue.LocalService,
	onBack func(),
	loadingView *loading.View,
) *Screen {
	s := &Screen{
		window:          window,
		onBack:          onBack,
		root:            container.NewMax(loadingView.Content),
		content:         container.NewMax(),
		environments:    environments,
		items:           []environmentrecord.EnvironmentRecord{},
		selectedRows:    make(map[*variableRow]bool),
		isRemote:        context.IsRemote,
		selectedService: selectedService,
		service: environmentrecord.NewService(
			appDeps,
			context,
			environmentkeyService,
			environmentvalueService,
			masterKey,
		),
		loadingView: loadingView,
	}

	if len(environments) > 0 {
		s.selected = []string{environments[0].ID}
	}

	return s
}

func (s *Screen) Content() fyne.CanvasObject {
	return s.root
}

func (s *Screen) Show() {
	s.root.Objects = []fyne.CanvasObject{
		s.loadingView.Content,
	}
	s.root.Refresh()

	go func() {
		err := s.loadItems()

		fyne.Do(func() {
			if err != nil {
				s.showLoadError(err)
				return
			}

			s.showVariables()

			s.root.Objects = []fyne.CanvasObject{
				s.content,
			}
			s.root.Refresh()
		})
	}()
}

func (s *Screen) showLoadError(err error) {
	backButton := widget.NewButtonWithIcon(
		"Back",
		theme.NavigateBackIcon(),
		s.requestBack,
	)

	s.loadingView.ShowError(
		"Failed to load variables: "+err.Error(),
		backButton,
	)

	s.root.Objects = []fyne.CanvasObject{
		s.loadingView.Content,
	}
	s.root.Refresh()
}

func (s *Screen) loadItems() error {
	if s.service == nil {
		return fmt.Errorf("environment record service is not configured")
	}

	accessKeys := make(
		environmentrecord.EnvironmentAccessKeys,
		len(s.environments),
	)

	for _, env := range s.environments {
		accessKeys[environmentrecord.EnvironmentID(env.ID)] = env.UnwrappedKey
	}

	if err := s.service.SetConfig(
		s.selectedService.ID,
		string(s.selectedService.UnwrappedKey),
		accessKeys,
	); err != nil {
		return err
	}

	environmentIDs := make(
		[]environmentrecord.EnvironmentID,
		0,
		len(s.selected)+1,
	)

	for _, id := range s.visibleEnvironmentIDs() {
		environmentIDs = append(
			environmentIDs,
			environmentrecord.EnvironmentID(id),
		)
	}

	items, _, err := s.service.GetEnvironmentRecords(environmentIDs)
	if err != nil {
		return err
	}

	s.items = cloneItems(items)

	sort.SliceStable(s.items, func(i, j int) bool {
		a := s.items[i].Object
		b := s.items[j].Object

		if a == nil || b == nil {
			return a != nil
		}

		return a.Order < b.Order
	})

	s.rows = nil
	s.selectedRows = make(map[*variableRow]bool)
	s.dirty = false

	return nil
}

func (s *Screen) visibleEnvironmentIDs() []string {
	ids := make([]string, 0, len(s.selected)+1)
	ids = append(ids, s.selected...)
	ids = append(ids, string(environmentrecord.LocalEnvironmentID))

	return ids
}

func (s *Screen) selectedEnvironmentNames() string {
	names := make([]string, 0, len(s.selected)+1)

	for _, id := range s.visibleEnvironmentIDs() {
		names = append(names, s.environmentName(id))
	}

	return strings.Join(names, " · ")
}

func (s *Screen) showEnvironmentPicker() {
	selected := make(map[string]bool, len(s.selected))
	checks := make(map[string]*widget.Check, len(s.environments))

	for _, id := range s.selected {
		selected[id] = true
	}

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

		countLabel.SetText(fmt.Sprintf(
			"%d of 2 environments selected",
			count,
		))
	}

	for _, env := range s.environments {
		check := widget.NewCheck(env.Name, nil)
		check.SetChecked(selected[env.ID])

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
		checks[env.ID] = check

		list.Add(container.NewGridWrap(
			fyne.NewSize(360, 48),
			check,
		))
	}

	updateSelection()

	description := widget.NewLabel(
		"Select up to two environments.",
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
				if selected[env.ID] {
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

	header := container.NewBorder(
		nil,
		nil,
		container.NewHBox(backButton, title),
		widget.NewButton("Show Environments", s.showEnvironmentPicker),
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
		container.NewHBox(
			s.environmentRefreshButton(),
			envFileButton,
		),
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
	s.updateSaveButton()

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

func (s *Screen) environmentRefreshButton() fyne.CanvasObject {
	label := "Sync"
	action := func() {}

	if !s.isRemote {
		label = "Reload"
		action = s.reloadItems
	}

	button := widget.NewButtonWithIcon(
		label,
		theme.ViewRefreshIcon(),
		action,
	)
	button.Importance = widget.LowImportance

	return button
}

func (s *Screen) updateSaveButton() {
	if s.saveButton == nil {
		return
	}

	if s.dirty {
		s.saveButton.Enable()
	} else {
		s.saveButton.Disable()
	}
}

func (s *Screen) reloadItems() {
	if !s.hasChanges() {
		s.performReload()
		return
	}

	dialog.ShowConfirm(
		"Discard Changes?",
		"Reloading will discard all unsaved changes. Continue?",
		func(confirm bool) {
			if confirm {
				s.performReload()
			}
		},
		s.window,
	)
}

func (s *Screen) performReload() {
	s.loadingView.ShowLoading("Loading variables...")

	s.root.Objects = []fyne.CanvasObject{
		s.loadingView.Content,
	}
	s.root.Refresh()

	go func() {
		err := s.loadItems()

		fyne.Do(func() {
			if err != nil {
				s.showLoadError(err)
				return
			}

			s.showVariables()

			s.root.Objects = []fyne.CanvasObject{
				s.content,
			}
			s.root.Refresh()
		})
	}()
}

func itemName(item environmentrecord.EnvironmentRecord) string {
	if item.Object == nil {
		return ""
	}

	return item.Object.Name
}

func (s *Screen) initializeRows() {
	items := cloneItems(s.items)

	sort.SliceStable(items, func(i, j int) bool {
		orderI, orderJ := itemOrder(items[i]), itemOrder(items[j])

		if orderI != orderJ {
			return orderI < orderJ
		}

		return itemName(items[i]) < itemName(items[j])
	})

	s.rows = make([]*variableRow, 0, len(items)+1)
	s.selectedRows = make(map[*variableRow]bool)

	for _, item := range items {
		s.rows = append(s.rows, s.newRow(item, false))
	}

	s.rows = append(
		s.rows,
		s.newRow(environmentrecord.EnvironmentRecord{}, true),
	)
}

func (s *Screen) showEnvActions() {
	options := make([]string, 0, len(s.environments)+1)
	environmentIDs := make(map[string]string, len(s.environments)+1)

	options = append(options, "Local")
	environmentIDs["Local"] = string(environmentrecord.LocalEnvironmentID)

	selectedName := "Local"

	for _, env := range s.environments {
		options = append(options, env.Name)
		environmentIDs[env.Name] = env.ID

		if len(s.selected) > 0 && env.ID == s.selected[0] {
			selectedName = env.Name
		}
	}

	environmentSelect := widget.NewSelect(options, func(value string) {
		selectedName = value
	})
	environmentSelect.SetSelected(selectedName)

	var envDialog dialog.Dialog

	makeActionButton := func(
		label string,
		icon fyne.Resource,
		importance widget.Importance,
		action func(string),
	) *widget.Button {
		button := widget.NewButtonWithIcon(label, icon, func() {
			id, ok := environmentIDs[selectedName]
			if !ok {
				return
			}

			envDialog.Hide()
			action(id)
		})
		button.Importance = importance

		return button
	}

	importButton := makeActionButton(
		"Import",
		theme.UploadIcon(),
		widget.HighImportance,
		s.importEnv,
	)

	exportButton := makeActionButton(
		"Export",
		theme.DownloadIcon(),
		widget.LowImportance,
		s.exportEnv,
	)

	content := container.NewVBox(
		widget.NewLabel("Target Environment"),
		environmentSelect,
		container.NewGridWrap(fyne.NewSize(1, 4)),
		container.NewGridWithColumns(2, importButton, exportButton),
	)

	envDialog = dialog.NewCustom(
		"Environment File",
		"Close",
		container.NewGridWrap(
			fyne.NewSize(420, 220),
			container.NewPadded(content),
		),
		s.window,
	)

	envDialog.Show()
}
