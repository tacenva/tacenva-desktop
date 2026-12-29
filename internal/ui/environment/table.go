package environment

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tacenva/tacenva-core/util/credential"
	"github.com/tacenva/tacenva-services/app/environmentrecord"
	tacvarsenvironmentrecord "github.com/tacenva/tacvars-core/environmentrecord"
)

const (
	selectButtonWidth = 32
	dragHandleWidth   = 24
	dragRowHeight     = float32(40)
)

type variableRow struct {
	item          tacvarsenvironmentrecord.EnvironmentRecord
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
	environmentIDs := s.visibleEnvironmentIDs()

	for _, row := range s.rows {
		if row == nil {
			continue
		}

		if row.valueEntry == nil {
			row.valueEntry = make(map[string]*widget.Entry)
		}

		for _, id := range environmentIDs {
			if _, exists := row.valueEntry[id]; exists {
				continue
			}

			entry := widget.NewEntry()
			entry.SetPlaceHolder("Value")

			if !row.isNew {
				entry.SetText(s.secretValue(row.item, id))
			}

			if !s.isWriter &&
				id != string(environmentrecord.LocalEnvironmentID) {
				entry.Disable()
			}

			entry.OnChanged = func(string) {
				s.markDirty()
			}

			row.valueEntry[id] = entry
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

	headerLeft := []fyne.CanvasObject{
		selectionHeader,
	}

	if s.isWriter {
		dragHeader := container.NewGridWrap(
			fyne.NewSize(dragHandleWidth, 32),
			container.NewCenter(widget.NewLabel("")),
		)
		headerLeft = append(headerLeft, dragHeader)
	}

	headerContent := container.NewBorder(
		nil,
		nil,
		container.NewHBox(headerLeft...),
		nil,
		headerGrid,
	)

	s.table.Add(headerContent)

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
	}

	s.updateSelectionActions()
	s.updateSelectAllButton()
	s.table.Refresh()
}

func (s *Screen) newRow(
	item tacvarsenvironmentrecord.EnvironmentRecord,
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

	if !s.isWriter {
		row.keyEntry.Disable()
	}

	for _, id := range s.visibleEnvironmentIDs() {
		environmentID := id
		entry := widget.NewEntry()
		entry.SetPlaceHolder("Value")

		if !isNew {
			entry.SetText(s.secretValue(row.item, environmentID))
		}

		if !s.isWriter &&
			environmentID != string(environmentrecord.LocalEnvironmentID) {
			entry.Disable()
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

	// Variable column.
	var keyField fyne.CanvasObject

	if s.isWriter {
		keyField = row.keyEntry
	} else {
		key := ""

		if row.item.Object != nil {
			key = row.item.Object.Name
		}

		label := widget.NewLabel(key)
		label.Wrapping = fyne.TextWrapOff
		label.Truncation = fyne.TextTruncateEllipsis
		keyField = label
	}

	fields = append(fields, keyField)

	// Environment columns.
	for _, id := range environmentIDs {
		environmentID := id
		entry := row.valueEntry[environmentID]

		var valueField fyne.CanvasObject

		isLocal := environmentID == string(environmentrecord.LocalEnvironmentID)
		canManage := s.isWriter || isLocal

		if !s.isWriter && !isLocal {
			value := ""

			if entry != nil {
				value = entry.Text
			}

			if strings.TrimSpace(value) == "" {
				emptyLabel := widget.NewRichTextFromMarkdown("*Empty*")
				emptyLabel.Wrapping = fyne.TextWrapOff
				valueField = emptyLabel
			} else {
				valueLabel := widget.NewLabel(value)
				valueLabel.Wrapping = fyne.TextWrapOff
				valueLabel.Truncation = fyne.TextTruncateEllipsis
				valueField = valueLabel
			}
		} else {
			valueField = entry

			if canManage && entry != nil {
				var expired bool

				if row.item.ValueItems != nil {
					if valueItem, exists := (*row.item.ValueItems)[environmentID]; exists {
						if valueItem.Object != nil {
							period := valueItem.Object.RenewalPeriod
							lastRenewed := valueItem.Object.LastRenewedAt

							expired = period > 0 &&
								!lastRenewed.IsZero() &&
								time.Now().After(lastRenewed.Add(period))
						}
					}
				}

				settingsIcon := theme.SettingsIcon()

				if expired {
					settingsIcon = theme.WarningIcon()
				}

				var settingsButton *widget.Button

				settingsButton = widget.NewButtonWithIcon(
					"",
					settingsIcon,
					func() {
						settingsMenu := fyne.NewMenu("",
							fyne.NewMenuItem("Generate Random Value", func() {
								s.generateRandomValue(row, environmentID)
							}),
							fyne.NewMenuItem("Generate with Options...", func() {
								s.showGenerateDialog(row, environmentID)
							}),
							fyne.NewMenuItemSeparator(),
							fyne.NewMenuItem("Renewal Settings", func() {
								s.showRenewalDialog(row, environmentID)
							}),
						)

						popup := widget.NewPopUpMenu(
							settingsMenu,
							s.window.Canvas(),
						)

						position := fyne.CurrentApp().Driver().AbsolutePositionForObject(
							settingsButton,
						)

						popup.ShowAtPosition(position)
					},
				)

				if expired {
					settingsButton.Importance = widget.HighImportance
				} else {
					settingsButton.Importance = widget.LowImportance
				}

				settingsButton.Resize(fyne.NewSize(28, 28))

				valueField = container.NewBorder(
					nil,
					nil,
					nil,
					settingsButton,
					entry,
				)
			}
		}

		fields = append(fields, valueField)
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

	selectionColumn := container.NewCenter(selection)

	if row.isNew {
		selection.Disable()
	}

	searching := s.searchEntry != nil &&
		strings.TrimSpace(s.searchEntry.Text) != ""

	rowLeft := []fyne.CanvasObject{
		selectionColumn,
	}

	if s.isWriter {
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

		rowLeft = append(rowLeft, dragHandle)
	}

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
			container.NewHBox(rowLeft...),
			nil,
			fieldGrid,
		),
	)

	return container.NewBorder(
		indicator,
		nil,
		nil,
		nil,
		rowContent,
	)
}

const defaultRandomTokenSize uint = 32

const maxRandomTokenSize uint = 4096

func (s *Screen) generateRandomValue(
	row *variableRow,
	environmentID string,
) {
	if row == nil {
		return
	}

	entry := row.valueEntry[environmentID]
	if entry == nil {
		return
	}

	value, err := credential.Generate(defaultRandomTokenSize)
	if err != nil {
		dialog.ShowError(err, s.window)
		return
	}

	s.applyGeneratedValue(row, environmentID, value)
}

func (s *Screen) showGenerateDialog(
	row *variableRow,
	environmentID string,
) {
	if row == nil || row.valueEntry[environmentID] == nil {
		return
	}

	sizeEntry := widget.NewEntry()
	sizeEntry.SetText(strconv.Itoa(int(defaultRandomTokenSize)))

	valueEntry := widget.NewEntry()
	valueEntry.SetPlaceHolder("Generated value")
	// valueEntry.SetReadOnly(true)

	regenerateButton := widget.NewButton(
		"Regenerate",
		nil,
	)

	generate := func() error {
		size, err := strconv.ParseUint(
			strings.TrimSpace(sizeEntry.Text),
			10,
			32,
		)
		if err != nil || size == 0 || size > uint64(maxRandomTokenSize) {
			return fmt.Errorf(
				"random byte size must be between 1 and %d",
				maxRandomTokenSize,
			)
		}

		value, err := credential.Generate(uint(size))
		if err != nil {
			return err
		}

		valueEntry.SetText(value)
		return nil
	}

	regenerateButton.OnTapped = func() {
		if err := generate(); err != nil {
			dialog.ShowError(err, s.window)
		}
	}

	if err := generate(); err != nil {
		dialog.ShowError(err, s.window)
		return
	}

	sizeContainer := container.NewBorder(
		nil,
		nil,
		nil,
		widget.NewLabel("bytes"),
		sizeEntry,
	)

	valueContainer := container.NewBorder(
		nil,
		nil,
		nil,
		regenerateButton,
		valueEntry,
	)

	form := widget.NewForm(
		widget.NewFormItem("Random Bytes", sizeContainer),
		widget.NewFormItem("Preview", valueContainer),
	)

	content := container.NewGridWrap(
		fyne.NewSize(440, 150),
		form,
	)

	dialog.ShowCustomConfirm(
		"Generate Random Value",
		"Use Value",
		"Cancel",
		content,
		func(ok bool) {
			if !ok {
				return
			}

			s.applyGeneratedValue(
				row,
				environmentID,
				valueEntry.Text,
			)
		},
		s.window,
	)
}

func (s *Screen) applyGeneratedValue(
	row *variableRow,
	environmentID string,
	value string,
) {
	if row == nil {
		return
	}

	entry := row.valueEntry[environmentID]
	if entry == nil {
		return
	}

	apply := func() {
		entry.SetText(value)
		s.markDirty()
	}

	if entry.Text == "" {
		apply()
		return
	}

	dialog.ShowConfirm(
		"Replace Value?",
		"The existing value will be replaced. This action cannot be undone.",
		func(confirm bool) {
			if confirm {
				apply()
			}
		},
		s.window,
	)
}

func (s *Screen) promoteEmptyRow(row *variableRow) {
	if !s.isWriter || !row.isNew {
		return
	}

	row.isNew = false
	row.item = newLocalItem()

	s.rows = append(
		s.rows,
		s.newRow(tacvarsenvironmentrecord.EnvironmentRecord{}, true),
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

	active = append(active[:index], active[index+1:]...)

	active = append(active, nil)
	copy(active[target+1:], active[target:])
	active[target] = row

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

	normalizeOrder(s.rows, min(index, target))

	s.markDirty()
	s.buildTable()
}

func normalizeOrder(rows []*variableRow, start int) {
	order := 0

	for _, row := range rows {
		if row.isNew || isDeleted(row.item) {
			continue
		}

		if order < start {
			order++
			continue
		}

		if row.item.Object.Order == order {
			break
		}

		item := cloneItem(row.item)
		ensureItemEntity(&item)
		item.Object.Order = order
		row.item = item

		order++
	}
}
