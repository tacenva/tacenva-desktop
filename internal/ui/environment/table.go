package environment

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tacenva/tacenva-services/app/environmentrecord"
)

const (
	selectButtonWidth = 32
	dragHandleWidth   = 24
	dragRowHeight     = float32(40)
)

type variableRow struct {
	item          environmentrecord.EnvironmentRecord
	keyEntry      *widget.Entry
	valueEntry    map[string]*widget.Entry
	isNew         bool
	dropIndicator *canvas.Rectangle
	background    *canvas.Rectangle
}

type rowDragHandle struct {
	*widget.Label
	distance float32
	onDrag   func(float32)
	onDrop   func(int)
}

func newRowDragHandle(
	onDrag func(float32),
	onDrop func(int),
) *rowDragHandle {
	label := widget.NewLabel("⠿")
	label.Alignment = fyne.TextAlignCenter

	return &rowDragHandle{
		Label:  label,
		onDrag: onDrag,
		onDrop: onDrop,
	}
}

func (h *rowDragHandle) Dragged(event *fyne.DragEvent) {
	if h.onDrop == nil {
		return
	}

	h.distance += event.Dragged.DY

	if h.onDrag != nil {
		h.onDrag(h.distance)
	}
}

func (h *rowDragHandle) DragEnd() {
	steps := int(h.distance / dragRowHeight)
	h.distance = 0

	if h.onDrop != nil {
		h.onDrop(steps)
	}
}

func (h *rowDragHandle) Cursor() desktop.Cursor {
	return desktop.PointerCursor
}

func (s *Screen) ensureVisibleEnvironmentEntries() {
	for _, row := range s.rows {
		if row.valueEntry == nil {
			row.valueEntry = make(map[string]*widget.Entry)
		}

		for _, id := range s.visibleEnvironmentIDs() {
			if _, exists := row.valueEntry[id]; exists {
				continue
			}

			environmentID := id
			entry := widget.NewEntry()
			entry.SetPlaceHolder("Value")

			if !row.isNew {
				entry.SetText(s.secretValue(row.item, environmentID))
			}

			entry.OnChanged = func(string) {
				s.markDirty()
			}

			row.valueEntry[environmentID] = entry
		}
	}
}

func (s *Screen) syncRowsToItems() {
	for index, row := range s.rows {
		if row.isNew || isDeleted(row.item) {
			continue
		}

		item := cloneItem(row.item)
		ensureItemEntity(&item)

		item.Object.Name = strings.TrimSpace(row.keyEntry.Text)
		item.Object.Order = index

		s.updateSecrets(&item, row)
		row.item = item
	}
}

func (s *Screen) buildTable() {
	s.table.Objects = nil
	s.rowBackgrounds = make(map[*variableRow]*canvas.Rectangle)
	s.dropIndicators = nil
	s.draggedRow = nil
	s.dragTarget = -1

	environmentIDs := s.visibleEnvironmentIDs()

	headers := []fyne.CanvasObject{
		widget.NewLabelWithStyle(
			"Variable",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
	}

	for _, id := range environmentIDs {
		headers = append(headers, widget.NewLabelWithStyle(
			s.environmentName(id),
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		))
	}

	headerGrid := container.NewGridWithColumns(len(headers), headers...)

	s.selectAllButton = widget.NewCheck("", nil)

	selectionHeader := container.NewGridWrap(
		fyne.NewSize(selectButtonWidth, 32),
		container.NewCenter(s.selectAllButton),
	)

	dragHeader := container.NewGridWrap(
		fyne.NewSize(dragHandleWidth, 32),
		container.NewCenter(widget.NewLabel("")),
	)

	headerContent := container.NewBorder(
		nil,
		nil,
		container.NewHBox(selectionHeader, dragHeader),
		nil,
		headerGrid,
	)

	s.table.Add(headerContent)
	s.table.Add(widget.NewSeparator())

	search := ""
	if s.searchEntry != nil {
		search = strings.ToLower(strings.TrimSpace(s.searchEntry.Text))
	}

	for _, row := range s.rows {
		if isDeleted(row.item) {
			continue
		}

		if !row.isNew && search != "" &&
			!strings.Contains(strings.ToLower(row.keyEntry.Text), search) {
			continue
		}

		s.table.Add(s.renderRow(row))

		if !row.isNew && search == "" {
			indicator := canvas.NewRectangle(color.NRGBA{})
			indicator.SetMinSize(fyne.NewSize(0, 5))

			s.dropIndicators = append(s.dropIndicators, indicator)
			s.table.Add(indicator)
		}

		s.table.Add(widget.NewSeparator())
	}

	s.updateSelectionActions()
	s.updateSelectAllButton()
	s.table.Refresh()
}

func (s *Screen) newRow(
	item environmentrecord.EnvironmentRecord,
	isNew bool,
) *variableRow {
	row := &variableRow{
		item:       cloneItem(item),
		keyEntry:   widget.NewEntry(),
		valueEntry: make(map[string]*widget.Entry),
		isNew:      isNew,
	}

	if !isNew && row.item.Object != nil {
		row.keyEntry.SetText(row.item.Object.Name)
	}

	row.keyEntry.SetPlaceHolder("Variable name")

	for _, id := range s.visibleEnvironmentIDs() {
		environmentID := id
		entry := widget.NewEntry()
		entry.SetPlaceHolder("Value")

		if !isNew {
			entry.SetText(s.secretValue(row.item, environmentID))
		}

		row.valueEntry[environmentID] = entry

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
	environmentIDs := s.visibleEnvironmentIDs()

	fields := make([]fyne.CanvasObject, 0, len(environmentIDs)+1)
	fields = append(fields, row.keyEntry)

	for _, id := range environmentIDs {
		environmentID := id

		settingsButton := widget.NewButtonWithIcon(
			"",
			theme.SettingsIcon(),
			func() {
				s.showRenewalDialog(row, environmentID)
			},
		)
		settingsButton.Importance = widget.LowImportance
		settingsButton.Resize(fyne.NewSize(28, 28))

		fields = append(fields, container.NewBorder(
			nil,
			nil,
			nil,
			settingsButton,
			row.valueEntry[environmentID],
		))
	}

	fieldGrid := container.NewGridWithColumns(len(fields), fields...)

	selection := widget.NewCheck("", func(checked bool) {
		if checked {
			s.selectedRows[row] = true
		} else {
			delete(s.selectedRows, row)
		}

		s.updateSelectionActions()
	})

	selection.SetChecked(s.selectedRows[row])

	selectionColumn := container.NewGridWrap(
		fyne.NewSize(selectButtonWidth, 32),
		container.NewCenter(selection),
	)

	if row.isNew {
		selection.Disable()
	}

	searching := s.searchEntry != nil &&
		strings.TrimSpace(s.searchEntry.Text) != ""

	var dragHandle fyne.CanvasObject

	if row.isNew || searching {
		label := widget.NewLabel("⠿")
		label.Alignment = fyne.TextAlignCenter
		dragHandle = label
	} else {
		dragHandle = newRowDragHandle(
			func(distance float32) {
				s.updateRowDrag(row, distance)
			},
			func(steps int) {
				s.resetDragVisuals()
				s.moveRowBy(row, steps)
			},
		)
	}

	dragColumn := container.NewGridWrap(
		fyne.NewSize(dragHandleWidth, 32),
		container.NewCenter(dragHandle),
	)

	background := canvas.NewRectangle(color.NRGBA{})
	indicator := canvas.NewRectangle(color.NRGBA{})

	row.background = background
	row.dropIndicator = indicator
	s.rowBackgrounds[row] = background

	rowContent := container.NewStack(
		background,
		container.NewBorder(
			nil,
			nil,
			container.NewHBox(selectionColumn, dragColumn),
			nil,
			fieldGrid,
		),
	)

	return container.NewBorder(indicator, nil, nil, nil, rowContent)
}

func (s *Screen) promoteEmptyRow(row *variableRow) {
	if !row.isNew {
		return
	}

	row.isNew = false
	row.item = newLocalItem()

	s.rows = append(
		s.rows,
		s.newRow(environmentrecord.EnvironmentRecord{}, true),
	)

	s.buildTable()
}

func (s *Screen) rowIndex(target *variableRow) int {
	for i, row := range s.rows {
		if row == target {
			return i
		}
	}

	return -1
}

func (s *Screen) updateRowDrag(row *variableRow, distance float32) {
	index := s.rowIndex(row)
	if index < 0 {
		return
	}

	activeRows := s.activeRows()
	lastIndex := len(activeRows) - 1
	if lastIndex < 0 {
		return
	}

	activeIndex := -1
	for i, current := range activeRows {
		if current == row {
			activeIndex = i
			break
		}
	}

	if activeIndex < 0 {
		return
	}

	target := activeIndex + int(distance/dragRowHeight)

	if target < 0 {
		target = 0
	}
	if target > lastIndex {
		target = lastIndex
	}

	s.draggedRow = row
	s.dragTarget = target
	s.refreshDragVisuals()
}

func (s *Screen) refreshDragVisuals() {
	activeRows := s.activeRows()

	var targetRow *variableRow
	if s.dragTarget >= 0 && s.dragTarget < len(activeRows) {
		targetRow = activeRows[s.dragTarget]
	}

	for row, background := range s.rowBackgrounds {
		background.FillColor = color.NRGBA{}

		if row == s.draggedRow {
			background.FillColor = theme.HoverColor()
		}

		background.Refresh()

		if row.dropIndicator == nil {
			continue
		}

		row.dropIndicator.FillColor = color.NRGBA{}

		if row == targetRow {
			row.dropIndicator.FillColor = theme.PrimaryColor()
		}

		row.dropIndicator.Refresh()
	}
}

func (s *Screen) resetDragVisuals() {
	s.draggedRow = nil
	s.dragTarget = -1
	s.refreshDragVisuals()
}

func (s *Screen) activeRows() []*variableRow {
	rows := make([]*variableRow, 0, len(s.rows))

	for _, row := range s.rows {
		if row.isNew || isDeleted(row.item) {
			continue
		}

		rows = append(rows, row)
	}

	return rows
}

func (s *Screen) moveRowBy(row *variableRow, steps int) {
	if steps == 0 || row.isNew || isDeleted(row.item) {
		return
	}

	active := s.activeRows()
	index := -1

	for i, current := range active {
		if current == row {
			index = i
			break
		}
	}

	if index < 0 {
		return
	}

	target := index + steps

	if target < 0 {
		target = 0
	}
	if target >= len(active) {
		target = len(active) - 1
	}
	if target == index {
		return
	}

	active = append(active[:target], append([]*variableRow{row}, active[target:]...)...)
	if target < index {
		active = append(active[:index+1], active[index+2:]...)
	} else {
		active = append(active[:index], active[index+1:]...)
	}

	ordered := make([]*variableRow, 0, len(s.rows))
	activeIndex := 0

	for _, current := range s.rows {
		if current.isNew || isDeleted(current.item) {
			ordered = append(ordered, current)
			continue
		}

		ordered = append(ordered, active[activeIndex])
		activeIndex++
	}

	s.rows = ordered
	s.markDirty()
	s.buildTable()
}
