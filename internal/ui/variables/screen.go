package variables

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	tacvarsentity "github.com/tacenva/tacvars-core/entity"
	"github.com/tacenva/tacvars-core/servicerecord"
)

const selectButtonWidth = 36

type Environment struct {
	ID   string
	Name string
}

type variableRow struct {
	item       servicerecord.LocalItem
	keyEntry   *widget.Entry
	valueEntry map[string]*widget.Entry
	isNew      bool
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
}

func NewScreenWithEnvironments(
	window fyne.Window,
	environments []Environment,
	isRemote bool,
	onBack func(),
) *Screen {
	items := []servicerecord.LocalItem{}

	screen := &Screen{
		window:       window,
		onBack:       onBack,
		content:      container.NewMax(),
		environments: append([]Environment(nil), environments...),
		items:        cloneItems(items),
		selectedRows: make(map[*variableRow]bool),
		isRemote:     isRemote,
	}

	if len(screen.environments) > 0 {
		screen.selected = []string{screen.environments[0].ID}
	}

	return screen
}

func (s *Screen) SetOnSave(fn func([]servicerecord.LocalItem) error) {
	s.onSave = fn
}

func (s *Screen) Content() fyne.CanvasObject {
	return s.content
}

func (s *Screen) Show() {
	if len(s.environments) == 0 {
		s.showEmptyState()
		return
	}

	s.showVariables()
}

func (s *Screen) showEmptyState() {
	message := widget.NewLabel("No environments available.")
	message.Alignment = fyne.TextAlignCenter

	backButton := widget.NewButtonWithIcon(
		"Back",
		theme.NavigateBackIcon(),
		func() {
			if s.onBack != nil {
				s.onBack()
			}
		},
	)

	s.content.Objects = []fyne.CanvasObject{
		container.NewBorder(
			nil,
			nil,
			backButton,
			nil,
			container.NewCenter(message),
		),
	}

	s.content.Refresh()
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
		list.Add(check)
	}

	updateSelection()

	description := widget.NewLabel(
		"Select one or two environments to view their variables.",
	)
	description.Wrapping = fyne.TextWrapWord

	content := container.NewVBox(
		description,
		list,
		countLabel,
	)

	dialog.ShowCustomConfirm(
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

			if len(newSelected) == 0 {
				dialog.ShowInformation(
					"Select Environments",
					"Select at least one environment.",
					s.window,
				)
				s.showEnvironmentPicker()
				return
			}

			s.selected = newSelected
			s.showVariables()
		},
		s.window,
	)
}

func (s *Screen) showVariables() {
	backButton := widget.NewButtonWithIcon(
		"",
		theme.NavigateBackIcon(),
		func() {
			if s.onBack != nil {
				s.onBack()
			}
		},
	)

	title := widget.NewLabelWithStyle(
		"Variables",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	changeButton := widget.NewButton(
		"Change Environments",
		s.showEnvironmentPicker,
	)

	header := container.NewBorder(
		nil,
		nil,
		container.NewHBox(backButton, title),
		changeButton,
	)

	selectedLabel := widget.NewLabel(
		s.selectedEnvironmentNames(),
	)
	selectedLabel.TextStyle = fyne.TextStyle{Italic: true}

	s.rows = nil
	s.selectedRows = make(map[*variableRow]bool)

	for _, item := range s.items {
		s.rows = append(s.rows, s.newRow(item, false))
	}

	s.rows = append(
		s.rows,
		s.newRow(servicerecord.LocalItem{}, true),
	)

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

	selectionButtons := []fyne.CanvasObject{
		s.selectionActions,
	}

	if s.isRemote {
		syncButton := widget.NewButtonWithIcon(
			"Sync",
			theme.ViewRefreshIcon(),
			func() {},
		)
		syncButton.Importance = widget.LowImportance
		selectionButtons = append(selectionButtons, syncButton)
	} else {
		reloadButton := widget.NewButtonWithIcon(
			"Reload",
			theme.ViewRefreshIcon(),
			func() {},
		)
		reloadButton.Importance = widget.LowImportance
		selectionButtons = append(selectionButtons, reloadButton)
	}

	toolbar := container.NewBorder(
		nil,
		nil,
		searchButton,
		container.NewHBox(selectionButtons...),
		s.searchEntry,
	)

	s.table = container.NewVBox()
	s.selectAllButton = nil
	s.buildTable()

	s.saveButton = widget.NewButton(
		"Save Changes",
		s.saveChanges,
	)
	s.saveButton.Importance = widget.HighImportance
	s.saveButton.Disable()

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

func (s *Screen) buildTable() {
	s.table.Objects = nil

	headers := []fyne.CanvasObject{
		widget.NewLabelWithStyle(
			"Variable",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
	}

	for _, id := range s.selected {
		headers = append(
			headers,
			widget.NewLabelWithStyle(
				s.environmentName(id),
				fyne.TextAlignLeading,
				fyne.TextStyle{Bold: true},
			),
		)
	}

	headerGrid := container.NewGridWithColumns(
		len(headers),
		headers...,
	)

	// Checkbox Select All tetap berada di header kolom selection.
	// Callback dikelola oleh updateSelectAllButton().
	s.selectAllButton = widget.NewCheck("", nil)

	selectionHeader := container.NewGridWrap(
		fyne.NewSize(selectButtonWidth, 32),
		container.NewCenter(s.selectAllButton),
	)

	s.table.Add(
		container.NewBorder(
			nil,
			nil,
			selectionHeader,
			nil,
			headerGrid,
		),
	)

	s.table.Add(widget.NewSeparator())

	search := ""
	if s.searchEntry != nil {
		search = strings.ToLower(strings.TrimSpace(s.searchEntry.Text))
	}

	for _, row := range s.rows {
		if !row.isNew && search != "" &&
			!strings.Contains(
				strings.ToLower(row.keyEntry.Text),
				search,
			) {
			continue
		}

		s.table.Add(s.renderRow(row))
		s.table.Add(widget.NewSeparator())
	}

	s.updateSelectionActions()
	s.updateSelectAllButton()
	s.table.Refresh()
}

func (s *Screen) newRow(
	item servicerecord.LocalItem,
	isNew bool,
) *variableRow {
	row := &variableRow{
		item:       cloneItem(item),
		keyEntry:   widget.NewEntry(),
		valueEntry: make(map[string]*widget.Entry),
		isNew:      isNew,
	}

	if !isNew &&
		row.item.EnvVar != nil &&
		row.item.EnvironmentVariable != nil {
		row.keyEntry.SetText(row.item.Name)
	}

	row.keyEntry.SetPlaceHolder("Variable name")

	for _, id := range s.selected {
		entry := widget.NewEntry()
		entry.SetPlaceHolder("Value")

		if !isNew {
			entry.SetText(s.secretValue(row.item, id))
		}

		row.valueEntry[id] = entry

		entry.OnChanged = func(string) {
			s.markDirty()
		}
	}

	row.keyEntry.OnChanged = func(value string) {
		s.markDirty()

		if row.isNew && strings.TrimSpace(value) != "" {
			s.promoteEmptyRow(row)
		}
	}

	return row
}

func (s *Screen) renderRow(row *variableRow) fyne.CanvasObject {
	var selectCell fyne.CanvasObject

	if row.isNew {
		selectCell = container.NewGridWrap(
			fyne.NewSize(selectButtonWidth, 36),
			widget.NewLabel(""),
		)
	} else {
		check := widget.NewCheck("", nil)
		check.SetChecked(s.selectedRows[row])

		check.OnChanged = func(checked bool) {
			if checked {
				s.selectedRows[row] = true
			} else {
				delete(s.selectedRows, row)
			}

			s.updateSelectionActions()
			s.updateSelectAllButton()
		}

		selectCell = container.NewGridWrap(
			fyne.NewSize(selectButtonWidth, 36),
			container.NewCenter(check),
		)
	}

	fields := []fyne.CanvasObject{
		row.keyEntry,
	}

	for _, id := range s.selected {
		fields = append(fields, row.valueEntry[id])
	}

	fieldGrid := container.NewGridWithColumns(
		len(fields),
		fields...,
	)

	return container.NewBorder(
		nil,
		nil,
		selectCell,
		nil,
		fieldGrid,
	)
}

func (s *Screen) updateSelectionActions() {
	if s.selectionActions == nil {
		return
	}

	s.selectionActions.Objects = nil

	count := len(s.selectedRows)

	if count > 0 {
		deleteButton := widget.NewButtonWithIcon(
			fmt.Sprintf("%d Item", count),
			theme.DeleteIcon(),
			s.confirmDeleteSelected,
		)
		deleteButton.Importance = widget.DangerImportance

		s.selectionActions.Add(deleteButton)
	}

	s.selectionActions.Refresh()
}

func (s *Screen) updateSelectAllButton() {
	if s.selectAllButton == nil {
		return
	}

	total := 0
	selected := 0

	for _, row := range s.rows {
		if row.isNew {
			continue
		}

		total++

		if s.selectedRows[row] {
			selected++
		}
	}

	// Hindari callback terpanggil saat status checkbox diperbarui.
	s.selectAllButton.OnChanged = nil
	s.selectAllButton.SetChecked(total > 0 && selected == total)

	if total == 0 {
		s.selectAllButton.Disable()
	} else {
		s.selectAllButton.Enable()
	}

	s.selectAllButton.OnChanged = func(checked bool) {
		s.selectedRows = make(map[*variableRow]bool)

		if checked {
			// Pilih semua row, termasuk yang tidak terlihat karena search.
			for _, row := range s.rows {
				if !row.isNew {
					s.selectedRows[row] = true
				}
			}
		}

		s.buildTable()
	}
}

func (s *Screen) confirmDeleteSelected() {
	count := len(s.selectedRows)
	if count == 0 {
		return
	}

	message := fmt.Sprintf(
		"Are you sure you want to delete %d selected variable(s)?",
		count,
	)

	dialog.ShowConfirm(
		"Delete Variables",
		message,
		func(confirmed bool) {
			if !confirmed {
				return
			}

			s.deleteSelectedRows()
		},
		s.window,
	)
}

func (s *Screen) deleteSelectedRows() {
	updated := make([]*variableRow, 0, len(s.rows))

	for _, row := range s.rows {
		if s.selectedRows[row] {
			continue
		}

		updated = append(updated, row)
	}

	s.rows = updated
	s.selectedRows = make(map[*variableRow]bool)

	s.markDirty()
	s.buildTable()
}

func (s *Screen) promoteEmptyRow(row *variableRow) {
	if !row.isNew {
		return
	}

	row.isNew = false
	row.item = newLocalItem()

	s.rows = append(
		s.rows,
		s.newRow(servicerecord.LocalItem{}, true),
	)

	s.buildTable()
}

func (s *Screen) markDirty() {
	s.dirty = s.hasChanges()

	if s.saveButton == nil {
		return
	}

	if s.dirty {
		s.saveButton.Enable()
	} else {
		s.saveButton.Disable()
	}
}

func (s *Screen) hasChanges() bool {
	current := make([]servicerecord.LocalItem, 0, len(s.rows))

	for _, row := range s.rows {
		name := strings.TrimSpace(row.keyEntry.Text)

		if row.isNew && name == "" {
			allEmpty := true

			for _, entry := range row.valueEntry {
				if entry.Text != "" {
					allEmpty = false
					break
				}
			}

			if allEmpty {
				continue
			}
		}

		if name == "" {
			continue
		}

		item := cloneItem(row.item)

		if item.EnvVar == nil {
			item.EnvVar = &servicerecord.EnvVar{
				EnvironmentVariable: &tacvarsentity.EnvironmentVariable{
					Options: []string{},
				},
			}
		}

		if item.EnvironmentVariable == nil {
			item.EnvironmentVariable = &tacvarsentity.EnvironmentVariable{
				Options: []string{},
			}
		}

		item.Name = name
		s.updateSecrets(&item, row)

		current = append(current, item)
	}

	return !equalItems(current, s.items)
}

func equalItems(
	a []servicerecord.LocalItem,
	b []servicerecord.LocalItem,
) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i].ID != b[i].ID ||
			a[i].Name != b[i].Name {
			return false
		}

		if a[i].Secrets == nil && b[i].Secrets == nil {
			continue
		}

		if a[i].Secrets == nil || b[i].Secrets == nil {
			return false
		}

		if len(*a[i].Secrets) != len(*b[i].Secrets) {
			return false
		}

		for envID, secretsA := range *a[i].Secrets {
			secretsB, exists := (*b[i].Secrets)[envID]
			if !exists || len(secretsA) != len(secretsB) {
				return false
			}

			for j := range secretsA {
				if secretsA[j].ID != secretsB[j].ID ||
					secretsA[j].Value != secretsB[j].Value {
					return false
				}
			}
		}
	}

	return true
}

func (s *Screen) saveChanges() {
	updated := make([]servicerecord.LocalItem, 0, len(s.rows))

	for _, row := range s.rows {
		name := strings.TrimSpace(row.keyEntry.Text)

		if name == "" {
			continue
		}

		item := cloneItem(row.item)

		if item.EnvVar == nil {
			item.EnvVar = &servicerecord.EnvVar{
				EnvironmentVariable: &tacvarsentity.EnvironmentVariable{
					Options: []string{},
				},
			}
		}

		if item.EnvironmentVariable == nil {
			item.EnvironmentVariable = &tacvarsentity.EnvironmentVariable{
				Options: []string{},
			}
		}

		item.Name = name

		s.updateSecrets(&item, row)

		updated = append(updated, item)
	}

	if err := validateItems(updated); err != nil {
		dialog.ShowError(err, s.window)
		return
	}

	if s.onSave != nil {
		if err := s.onSave(updated); err != nil {
			dialog.ShowError(err, s.window)
			return
		}
	}

	s.items = cloneItems(updated)
	s.dirty = false

	dialog.ShowInformation(
		"Variables",
		"Changes saved successfully.",
		s.window,
	)

	s.showVariables()
}

func (s *Screen) updateSecrets(
	item *servicerecord.LocalItem,
	row *variableRow,
) {
	secrets := make(
		map[servicerecord.EnvironmentID][]servicerecord.EnvSecret,
	)

	if item.Secrets != nil && *item.Secrets != nil {
		for id, list := range *item.Secrets {
			secrets[id] = append(
				[]servicerecord.EnvSecret(nil),
				list...,
			)
		}
	}

	for _, id := range s.selected {
		envID := servicerecord.EnvironmentID(id)
		value := row.valueEntry[id].Text

		list := secrets[envID]
		found := false

		for i := range list {
			secret := list[i]

			if secret.EnvironmentSecret == nil {
				continue
			}

			if secret.EnvironmentVariableID == item.ID {
				secret.Value = value
				list[i] = secret
				found = true
				break
			}
		}

		if !found {
			list = append(list, servicerecord.EnvSecret{
				EnvironmentSecret: &tacvarsentity.EnvironmentSecret{
					EnvironmentID:         id,
					EnvironmentVariableID: item.ID,
					Value:                 value,
				},
			})
		}

		secrets[envID] = list
	}

	item.Secrets = &secrets
}

func (s *Screen) secretValue(
	item servicerecord.LocalItem,
	environmentID string,
) string {
	if item.Secrets == nil || *item.Secrets == nil {
		return ""
	}

	secrets := (*item.Secrets)[servicerecord.EnvironmentID(environmentID)]

	for _, secret := range secrets {
		if secret.EnvironmentSecret == nil {
			continue
		}

		if item.EnvVar != nil &&
			secret.EnvironmentVariableID == item.ID {
			return secret.Value
		}
	}

	return ""
}

func newLocalItem() servicerecord.LocalItem {
	return servicerecord.LocalItem{
		EnvVar: &servicerecord.EnvVar{
			EnvironmentVariable: &tacvarsentity.EnvironmentVariable{
				Options: []string{},
			},
		},
		Secrets: &map[servicerecord.EnvironmentID][]servicerecord.EnvSecret{},
	}
}

func validateItems(items []servicerecord.LocalItem) error {
	seen := make(map[string]bool)

	for _, item := range items {
		if item.EnvVar == nil ||
			item.EnvironmentVariable == nil {
			continue
		}

		name := strings.TrimSpace(item.Name)

		if name == "" {
			continue
		}

		if seen[name] {
			return fmt.Errorf(
				"duplicate variable name: %s",
				name,
			)
		}

		seen[name] = true
	}

	return nil
}

func cloneItems(
	items []servicerecord.LocalItem,
) []servicerecord.LocalItem {
	result := make([]servicerecord.LocalItem, len(items))

	for i, item := range items {
		result[i] = cloneItem(item)
	}

	return result
}

func cloneItem(
	item servicerecord.LocalItem,
) servicerecord.LocalItem {
	result := item

	if item.EnvVar != nil {
		envVar := *item.EnvVar

		if item.EnvironmentVariable != nil {
			variable := *item.EnvironmentVariable
			variable.Options = append(
				[]string(nil),
				item.EnvironmentVariable.Options...,
			)

			envVar.EnvironmentVariable = &variable
		}

		result.EnvVar = &envVar
	}

	if item.Secrets != nil {
		secrets := make(
			map[servicerecord.EnvironmentID][]servicerecord.EnvSecret,
		)

		for id, list := range *item.Secrets {
			clonedList := make([]servicerecord.EnvSecret, len(list))

			for i, secret := range list {
				clonedSecret := secret

				if secret.EnvironmentSecret != nil {
					entity := *secret.EnvironmentSecret
					clonedSecret.EnvironmentSecret = &entity
				}

				clonedList[i] = clonedSecret
			}

			secrets[id] = clonedList
		}

		result.Secrets = &secrets
	}

	return result
}

func (s *Screen) environmentName(id string) string {
	for _, env := range s.environments {
		if env.ID == id {
			return env.Name
		}
	}

	return id
}

func (s *Screen) selectedEnvironmentNames() string {
	names := make([]string, 0, len(s.selected))

	for _, id := range s.selected {
		names = append(names, s.environmentName(id))
	}

	return strings.Join(names, " · ")
}
