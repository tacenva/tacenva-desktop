package environment

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tacenva/tacenva-core/entity"
	"github.com/tacenva/tacenva-services/app/environmentrecord"
)

func (s *Screen) selectedVariableCount() int {
	count := 0

	for row := range s.selectedRows {
		if row.isNew || isDeleted(row.item) {
			continue
		}

		count++
	}

	return count
}

func (s *Screen) updateSelectionActions() {
	if s.selectionActions == nil {
		return
	}

	s.selectionActions.Objects = nil

	count := s.selectedVariableCount()

	if count > 0 {
		copyButton := widget.NewButtonWithIcon(
			"Copy",
			theme.ContentCopyIcon(),
			s.showCopyDialog,
		)

		if s.isWriter {
			copyButton.Importance = widget.LowImportance
			deleteButton := widget.NewButtonWithIcon(
				"Delete",
				theme.DeleteIcon(),
				s.confirmDeleteSelected,
			)
			deleteButton.Importance = widget.DangerImportance

			s.selectionActions.Add(deleteButton)
		}

		s.selectionActions.Add(copyButton)
		s.selectionActions.Add(widget.NewLabel(
			fmt.Sprintf("%d item(s) selected", count),
		))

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
		if row.isNew || isDeleted(row.item) {
			continue
		}

		total++

		if s.selectedRows[row] {
			selected++
		}
	}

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
			for _, row := range s.rows {
				if !row.isNew && !isDeleted(row.item) {
					s.selectedRows[row] = true
				}
			}
		}

		s.buildTable()
	}
}

func (s *Screen) confirmDeleteSelected() {
	count := s.selectedVariableCount()
	if count == 0 {
		return
	}

	dialog.ShowConfirm(
		"Delete Variables",
		fmt.Sprintf(
			"Are you sure you want to delete %d selected variable(s)?",
			count,
		),
		func(confirmed bool) {
			if confirmed {
				s.deleteSelectedRows()
			}
		},
		s.window,
	)
}

func (s *Screen) deleteSelectedRows() {
	rows := make([]*variableRow, 0, len(s.rows))

	for _, row := range s.rows {
		if !s.selectedRows[row] {
			rows = append(rows, row)
			continue
		}

		if row.isNew {
			continue
		}

		if row.item.Operation != nil &&
			*row.item.Operation == entity.OperationCreate {
			continue
		}

		row.item.Operation = syncOperation(entity.OperationDelete)
		rows = append(rows, row)
	}

	s.rows = rows
	s.selectedRows = make(map[*variableRow]bool)
	s.markDirty()
	s.buildTable()
}

func (s *Screen) showCopyDialog() {
	if s.selectedVariableCount() == 0 {
		return
	}

	visibleIDs := s.visibleEnvironmentIDs()

	if len(visibleIDs) < 2 {
		dialog.ShowInformation(
			"Copy Variables",
			"At least two environments are required to copy values.",
			s.window,
		)
		return
	}

	environmentIDs := make(map[string]string, len(visibleIDs))
	options := make([]string, 0, len(visibleIDs))

	for _, id := range visibleIDs {
		name := s.environmentName(id)

		options = append(options, name)
		environmentIDs[name] = id
	}

	sourceID := visibleIDs[0]
	targetID := visibleIDs[1]

	sourceSelect := widget.NewSelect(options, func(value string) {
		if id, ok := environmentIDs[value]; ok {
			sourceID = id
		}
	})

	sourceSelect.SetSelected(s.environmentName(sourceID))

	targetOptions := options
	targetEnvironmentIDs := environmentIDs

	if !s.isWriter {
		localID := string(environmentrecord.LocalEnvironmentID)
		localName := s.environmentName(localID)

		targetOptions = []string{localName}
		targetEnvironmentIDs = map[string]string{
			localName: localID,
		}

		targetID = localID
	}

	targetSelect := widget.NewSelect(targetOptions, func(value string) {
		if id, ok := targetEnvironmentIDs[value]; ok {
			targetID = id
		}
	})

	targetSelect.SetSelected(s.environmentName(targetID))

	form := container.NewVBox(
		widget.NewLabel("Source Environment"),
		sourceSelect,
		widget.NewLabel("Target Environment"),
		targetSelect,
	)

	content := container.NewGridWrap(
		fyne.NewSize(420, 180),
		container.NewPadded(form),
	)

	dialog.ShowCustomConfirm(
		"Copy Variables",
		"Continue",
		"Cancel",
		content,
		func(ok bool) {
			if !ok {
				return
			}

			if sourceID == targetID {
				dialog.ShowInformation(
					"Copy Variables",
					"Source and target environments must be different.",
					s.window,
				)
				return
			}

			s.confirmCopySelected(sourceID, targetID)
		},
		s.window,
	)
}

func (s *Screen) confirmCopySelected(sourceID, targetID string) {
	localID := string(environmentrecord.LocalEnvironmentID)

	if !s.isWriter && targetID != localID {
		return
	}

	if sourceID == targetID {
		return
	}

	count := s.selectedVariableCount()
	if count == 0 {
		return
	}

	dialog.ShowConfirm(
		"Copy Environment Values",
		fmt.Sprintf(
			"Copy values from %s to %s for %d selected variable(s)?\n\nExisting target values will be overwritten.",
			s.environmentName(sourceID),
			s.environmentName(targetID),
			count,
		),
		func(confirmed bool) {
			if confirmed {
				s.copySelectedValues(sourceID, targetID)
			}
		},
		s.window,
	)
}

func (s *Screen) copySelectedValues(sourceID, targetID string) {
	localID := string(environmentrecord.LocalEnvironmentID)

	if sourceID == targetID {
		return
	}

	if !s.isWriter && targetID != localID {
		return
	}

	copied := 0

	for _, row := range s.rows {
		if row.isNew || isDeleted(row.item) || !s.selectedRows[row] {
			continue
		}

		sourceValue := s.secretValue(row.item, sourceID)

		if entry := row.valueEntry[sourceID]; entry != nil {
			sourceValue = entry.Text
		}

		s.setSecretValue(&row.item, targetID, sourceValue)

		if entry := row.valueEntry[targetID]; entry != nil {
			entry.SetText(sourceValue)
		}

		copied++
	}

	if copied == 0 {
		return
	}

	s.markDirty()

	dialog.ShowInformation(
		"Copy Environment Values",
		fmt.Sprintf(
			"%d variable(s) copied from %s to %s. Save changes to apply them.",
			copied,
			s.environmentName(sourceID),
			s.environmentName(targetID),
		),
		s.window,
	)
}
