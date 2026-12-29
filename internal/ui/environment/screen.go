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

	"github.com/tacenva/tacenva-core/genericerror"
	"github.com/tacenva/tacenva-desktop/internal/ui/loading"
	"github.com/tacenva/tacenva-services/app"
	"github.com/tacenva/tacenva-services/app/environmentrecord"

	"github.com/tacenva/tacvars-core/entity"
	tacvarsenvironmentrecord "github.com/tacenva/tacvars-core/environmentrecord"
)

type Screen struct {
	window  fyne.Window
	onBack  func()
	service *environmentrecord.Service

	selectedServiceData *entity.Service
	environmentList     *[]entity.Environment

	root             *fyne.Container
	content          *fyne.Container
	table            *fyne.Container
	searchEntry      *widget.Entry
	saveButton       *widget.Button
	selectionActions *fyne.Container
	selectAllButton  *widget.Check

	items          []tacvarsenvironmentrecord.EnvironmentRecord
	selectedEnvIDs []string

	rows         []*variableRow
	selectedRows map[*variableRow]bool
	dirty        bool
	isRemote     bool
	needSync     bool

	rowBackgrounds map[*variableRow]*canvas.Rectangle
	dropIndicators []*canvas.Rectangle
	draggedRow     *variableRow
	dragTarget     int

	loadingView *loading.View

	masterKey *string
	isWriter  bool
}

func NewScreenWithEnvironments(
	window fyne.Window,
	appDeps *app.Deps,
	context *app.Context,
	masterKey *string,
	selectedServiceData *entity.Service,
	environmentList *[]entity.Environment,
	environmentRecordKeyService *tacvarsenvironmentrecord.LocalService,
	onBack func(),
	loadingView *loading.View,
) *Screen {
	s := &Screen{
		window:       window,
		onBack:       onBack,
		root:         container.NewMax(loadingView.Content),
		content:      container.NewMax(),
		items:        []tacvarsenvironmentrecord.EnvironmentRecord{},
		selectedRows: make(map[*variableRow]bool),
		isRemote:     context.IsRemote,
		service: environmentrecord.NewService(
			appDeps,
			context,
			environmentRecordKeyService,
		),
		loadingView: loadingView,

		selectedServiceData: selectedServiceData,
		environmentList:     environmentList,

		masterKey: masterKey,
		isWriter:  context.SelectedSot.Auth.Level.AllowsWrite(),
	}

	if environmentList != nil && len(*environmentList) > 0 {
		s.selectedEnvIDs = append(
			s.selectedEnvIDs,
			(*s.environmentList)[0].ID,
		)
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
		return fmt.Errorf("service is not configured")
	}

	if err := genericerror.ValidateRequired(map[string]any{
		"service data":     s.selectedServiceData,
		"environment list": s.environmentList,
	}); err != nil {
		return err
	}

	if err := s.service.SetConfig(
		s.selectedServiceData.WrappedKey,
		*s.environmentList,
		*s.masterKey,
	); err != nil {
		return err
	}

	items, needSync, err := s.service.GetEnvironmentRecords(
		s.selectedServiceData.ID,
		s.environmentRecordIDs(),
	)
	if err != nil {
		return err
	}

	s.items = cloneItems(items)
	s.needSync = needSync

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

func (s *Screen) environmentRecordIDs() []tacvarsenvironmentrecord.EnvironmentID {
	visibleIDs := s.visibleEnvironmentIDs()

	ids := make(
		[]tacvarsenvironmentrecord.EnvironmentID,
		0,
		len(visibleIDs),
	)

	for _, id := range visibleIDs {
		ids = append(
			ids,
			tacvarsenvironmentrecord.EnvironmentID(id),
		)
	}

	return ids
}

func (s *Screen) visibleEnvironmentIDs() []string {
	ids := make([]string, 0, len(s.selectedEnvIDs)+1)
	ids = append(ids, s.selectedEnvIDs...)
	ids = append(ids, string(environmentrecord.LocalEnvironmentID))

	return ids
}

func (s *Screen) selectedEnvironmentNames() string {
	names := make([]string, 0, len(s.selectedEnvIDs)+1)

	for _, id := range s.visibleEnvironmentIDs() {
		names = append(names, s.environmentName(id))
	}

	return strings.Join(names, " · ")
}

func (s *Screen) showEnvironmentPicker() {
	selected := make(map[string]bool, len(s.selectedEnvIDs))
	checks := make(map[string]*widget.Check, len(*s.environmentList))

	for _, id := range s.selectedEnvIDs {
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

	for _, env := range *s.environmentList {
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

			for _, env := range *s.environmentList {
				if selected[env.ID] {
					newSelected = append(newSelected, env.ID)
				}
			}

			if err := s.updateSelectedEnvironments(newSelected); err != nil {
				dialog.ShowError(err, s.window)
				return
			}
		},
		s.window,
	)

	d.Resize(fyne.NewSize(440, 300))
	d.Show()
}

func (s *Screen) updateSelectedEnvironments(newSelected []string) error {
	if s.service == nil {
		return fmt.Errorf("service is not configured")
	}

	if err := genericerror.ValidateRequired(map[string]any{
		"service data":     s.selectedServiceData,
		"environment list": s.environmentList,
	}); err != nil {
		return err
	}

	wasDirty := s.dirty
	s.syncRowsToItems()

	oldSelected := make(map[string]bool, len(s.selectedEnvIDs))

	for _, id := range s.selectedEnvIDs {
		oldSelected[id] = true
	}

	addedEnvironmentIDs := make([]string, 0, len(newSelected))

	for _, id := range newSelected {
		if !oldSelected[id] {
			addedEnvironmentIDs = append(addedEnvironmentIDs, id)
		}
	}

	if len(addedEnvironmentIDs) > 0 {
		environmentIDs := make(
			[]tacvarsenvironmentrecord.EnvironmentID,
			0,
			len(newSelected)+1,
		)

		for _, id := range newSelected {
			environmentIDs = append(
				environmentIDs,
				tacvarsenvironmentrecord.EnvironmentID(id),
			)
		}

		environmentIDs = append(
			environmentIDs,
			tacvarsenvironmentrecord.EnvironmentID(
				environmentrecord.LocalEnvironmentID,
			),
		)

		if err := s.service.SetConfig(
			s.selectedServiceData.WrappedKey,
			*s.environmentList,
			*s.masterKey,
		); err != nil {
			return err
		}

		items, needSync, err := s.service.GetEnvironmentRecords(
			s.selectedServiceData.ID,
			environmentIDs,
		)
		if err != nil {
			return err
		}

		s.needSync = needSync

		rowsByID := make(map[string]*variableRow, len(s.rows))

		for _, row := range s.rows {
			if row == nil || row.isNew || row.item.Object == nil {
				continue
			}

			rowsByID[row.item.Object.ID] = row
		}

		for _, fetchedItem := range items {
			if fetchedItem.Object == nil {
				continue
			}

			if fetchedItem.ValueItems == nil ||
				*fetchedItem.ValueItems == nil {
				continue
			}

			keyID := fetchedItem.Object.ID

			row, exists := rowsByID[keyID]

			if exists && row != nil {
				if row.item.ValueItems == nil {
					values := make(map[tacvarsenvironmentrecord.EnvironmentID]tacvarsenvironmentrecord.ValueItem)
					row.item.ValueItems = &values
				}

				for _, environmentID := range addedEnvironmentIDs {
					id := tacvarsenvironmentrecord.EnvironmentID(environmentID)

					valueItem, exists := (*fetchedItem.ValueItems)[id]
					if !exists {
						continue
					}

					(*row.item.ValueItems)[id] = valueItem
				}
			}

			for i := range s.items {
				if s.items[i].Object == nil ||
					s.items[i].Object.ID != keyID {
					continue
				}

				if s.items[i].ValueItems == nil {
					values := make(map[tacvarsenvironmentrecord.EnvironmentID]tacvarsenvironmentrecord.ValueItem)
					s.items[i].ValueItems = &values
				}

				for _, environmentID := range addedEnvironmentIDs {
					id := tacvarsenvironmentrecord.EnvironmentID(environmentID)

					valueItem, exists := (*fetchedItem.ValueItems)[id]
					if !exists {
						continue
					}

					(*s.items[i].ValueItems)[id] = valueItem
				}

				break
			}
		}
	}

	s.selectedEnvIDs = newSelected
	s.dirty = wasDirty
	s.showVariables()
	s.dirty = wasDirty

	return nil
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

func (s *Screen) showLocalOnlyInformation() {
	title := widget.NewLabelWithStyle(
		"Shared Environments",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	sharedDescription := widget.NewLabel(
		"Changes made by users with write access can be applied to all users who have access to this service.",
	)
	sharedDescription.Wrapping = fyne.TextWrapWord

	localTitle := widget.NewLabelWithStyle(
		"Local Environment",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	localDescription := widget.NewLabel(
		"Changes are only stored on this device, regardless of your access level. They are never shared with other users or environments.",
	)
	localDescription.Wrapping = fyne.TextWrapWord

	content := container.NewVBox(
		title,
		sharedDescription,
		widget.NewSeparator(),
		localTitle,
		localDescription,
	)

	d := dialog.NewCustom(
		"Environment Information",
		"Close",
		container.NewPadded(content),
		s.window,
	)

	d.Resize(fyne.NewSize(440, 240))
	d.Show()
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

	var headerRight fyne.CanvasObject

	headerRight = widget.NewButton(
		"Show Environments",
		s.showEnvironmentPicker,
	)

	headerLeft := container.NewHBox(
		backButton,
		title,
	)

	header := container.NewBorder(
		nil,
		nil,
		headerLeft,
		headerRight,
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

	searchActions := []fyne.CanvasObject{
		s.environmentRefreshButton(),
	}

	if s.isWriter {
		envFileButton := widget.NewButtonWithIcon(
			"Env File",
			theme.FileIcon(),
			s.showEnvActions,
		)
		envFileButton.Importance = widget.LowImportance

		searchActions = append(searchActions, envFileButton)
	}

	searchRow := container.NewBorder(
		nil,
		nil,
		searchButton,
		container.NewHBox(searchActions...),
		s.searchEntry,
	)

	toolbar := container.NewVBox(
		searchRow,
		container.NewPadded(s.selectionActions),
	)

	s.table = container.NewVBox()
	s.selectAllButton = nil
	s.buildTable()

	s.saveButton = nil

	s.saveButton = widget.NewButton(
		"Save Changes",
		s.saveChanges,
	)
	s.saveButton.Importance = widget.HighImportance
	s.updateSaveButton()

	informationButton := widget.NewButtonWithIcon(
		"",
		theme.InfoIcon(),
		s.showLocalOnlyInformation,
	)
	informationButton.Importance = widget.LowImportance

	footerContent := container.NewVBox(
		widget.NewSeparator(),
		container.NewHBox(
			layout.NewSpacer(),
			informationButton,
			s.saveButton,
		),
	)

	body := container.NewBorder(
		container.NewVBox(
			selectedLabel,
			toolbar,
			widget.NewSeparator(),
		),
		footerContent,
		nil,
		nil,
		container.NewVScroll(s.table),
	)

	s.content.Objects = []fyne.CanvasObject{
		container.NewBorder(
			header,
			nil,
			nil,
			nil,
			body,
		),
	}

	s.content.Refresh()
}

func (s *Screen) environmentRefreshButton() fyne.CanvasObject {
	label := "Reload"
	action := s.reloadItems

	if s.isRemote {
		label = "Sync"
		action = s.syncItems
	}

	button := widget.NewButtonWithIcon(
		label,
		theme.ViewRefreshIcon(),
		action,
	)

	if s.isRemote && !s.needSync {
		button.Disable()
	}

	return button
}

func (s *Screen) syncItems() {
	if !s.isRemote {
		return
	}

	if s.hasChanges() {
		dialog.ShowInformation(
			"Unsaved Changes",
			"Save your changes before syncing.",
			s.window,
		)
		return
	}

	s.loadingView.ShowLoading("Syncing environment records...")

	s.root.Objects = []fyne.CanvasObject{
		s.loadingView.Content,
	}
	s.root.Refresh()

	go func() {
		err := s.service.SyncRecord(
			s.selectedServiceData.ID,
			s.environmentRecordIDs(),
		)

		if err == nil {
			err = s.loadItems()
		}

		fyne.Do(func() {
			if err != nil {
				s.root.Objects = []fyne.CanvasObject{
					s.content,
				}
				s.root.Refresh()

				dialog.ShowError(err, s.window)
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

func itemName(item tacvarsenvironmentrecord.EnvironmentRecord) string {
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

	if !s.isWriter {
		return
	}

	s.rows = append(
		s.rows,
		s.newRow(tacvarsenvironmentrecord.EnvironmentRecord{}, true),
	)
}

func (s *Screen) showEnvActions() {
	options := make([]string, 0, len(*s.environmentList)+1)
	environmentIDs := make(map[string]string, len(*s.environmentList)+1)

	options = append(options, "Local")
	environmentIDs["Local"] = string(environmentrecord.LocalEnvironmentID)

	selectedName := "Local"

	for _, env := range *s.environmentList {
		options = append(options, env.Name)
		environmentIDs[env.Name] = env.ID

		if len(s.selectedEnvIDs) > 0 && env.ID == s.selectedEnvIDs[0] {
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
