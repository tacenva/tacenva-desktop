package environment

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"

	"github.com/tacenva/tacenva-core/entity"
	tacvarsentity "github.com/tacenva/tacvars-core/entity"
	tacvarsenvironmentrecord "github.com/tacenva/tacvars-core/environmentrecord"
	"github.com/tacenva/tacvars-core/environmentvalue"
)

func (s *Screen) markDirty() {
	if !s.isWriter {
		return
	}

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
	if !s.isWriter {
		return false
	}

	current := s.collectItems()
	changed := !equalItems(current, s.items)

	return changed
}

func (s *Screen) collectItems() []tacvarsenvironmentrecord.EnvironmentRecord {
	result := make(
		[]tacvarsenvironmentrecord.EnvironmentRecord,
		0,
		len(s.rows),
	)

	order := 0

	for _, row := range s.rows {
		if row == nil || row.keyEntry == nil {
			continue
		}

		name := strings.TrimSpace(row.keyEntry.Text)

		if row.isNew {
			if name == "" {
				continue
			}

			item := newLocalItem()
			ensureItemEntity(&item)

			item.Object.Name = name
			item.Object.Order = order

			s.updateSecrets(&item, row)

			result = append(result, item)
			order++
			continue
		}

		item := cloneItem(row.item)

		if isDeleted(item) {
			result = append(result, item)
			continue
		}

		ensureItemEntity(&item)

		oldName := ""
		if row.item.Object != nil {
			oldName = row.item.Object.Name
		}

		nameChanged := name != oldName
		orderChanged := item.Object.Order != order

		item.Object.Name = name
		item.Object.Order = order

		if nameChanged || orderChanged {
			item.Operation = changedOperation(item.Operation)
		}

		s.updateSecrets(&item, row)

		result = append(result, item)
		order++
	}

	return result
}

func (s *Screen) updateSecrets(
	item *tacvarsenvironmentrecord.EnvironmentRecord,
	row *variableRow,
) {
	if item == nil || row == nil || isDeleted(*item) {
		return
	}

	ensureItemEntity(item)

	if item.ValueItems == nil || *item.ValueItems == nil {
		values := make(
			map[tacvarsenvironmentrecord.EnvironmentID]environmentvalue.ValueItem,
		)
		item.ValueItems = &values
	}

	for id, entry := range row.valueEntry {
		if entry == nil {
			continue
		}

		envID := id
		value := entry.Text

		valueItem, exists := (*item.ValueItems)[envID]

		if exists && valueItem.Object != nil {
			// Secret yang sudah dihapus tidak boleh dihidupkan kembali.
			if valueItem.Operation != nil &&
				*valueItem.Operation == entity.OperationDelete {
				continue
			}

			if valueItem.Object.Value != value {
				valueItem.Object.Value = value
				valueItem.Operation = changedOperation(valueItem.Operation)

				if valueItem.Object.RenewalPeriod > 0 && value != "" {
					valueItem.Object.LastRenewedAt = time.Now()
				}
			}

			(*item.ValueItems)[envID] = valueItem
			continue
		}

		if value == "" {
			continue
		}

		(*item.ValueItems)[envID] = environmentvalue.ValueItem{
			Object: &tacvarsentity.EnvironmentValue{
				ID:    item.Object.ID,
				Value: value,
			},
			Operation: syncOperation(entity.OperationCreate),
		}
	}
}

func (s *Screen) saveChanges() {
	updated := s.collectItems()

	if err := validateItems(updated); err != nil {
		dialog.ShowError(err, s.window)
		return
	}

	if s.service == nil {
		dialog.ShowError(
			fmt.Errorf("environment record service is not configured"),
			s.window,
		)
		return
	}

	if s.selectedServiceData == nil {
		dialog.ShowError(
			fmt.Errorf("no service selected"),
			s.window,
		)
		return
	}

	s.loadingView.ShowLoading("Saving environment records...")
	s.root.Objects = []fyne.CanvasObject{s.loadingView.Content}
	s.root.Refresh()

	go func() {
		needSync, err := s.service.Save(
			s.selectedServiceData.ID,
			s.selectedEnvIDs,
			&updated,
		)

		fyne.Do(func() {
			if err != nil {
				s.root.Objects = []fyne.CanvasObject{s.content}
				s.root.Refresh()
				dialog.ShowError(err, s.window)
				return
			}

			s.items = normalizeItems(updated)
			s.dirty = false
			s.needSync = needSync

			s.rows = nil
			s.selectedRows = make(map[*variableRow]bool)

			s.showVariables()

			s.root.Objects = []fyne.CanvasObject{s.content}
			s.root.Refresh()

			dialog.ShowInformation(
				"Variables",
				"Changes saved successfully.",
				s.window,
			)
		})
	}()
}

func equalItems(
	a []tacvarsenvironmentrecord.EnvironmentRecord,
	b []tacvarsenvironmentrecord.EnvironmentRecord,
) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i].Object == nil || b[i].Object == nil {
			if a[i].Object != b[i].Object {
				return false
			}
		} else if a[i].Object.ID != b[i].Object.ID ||
			a[i].Object.Name != b[i].Object.Name ||
			a[i].Object.Order != b[i].Object.Order {
			return false
		}

		if operationValue(a[i].Operation) !=
			operationValue(b[i].Operation) {
			return false
		}

		if !equalSecrets(a[i], b[i]) {
			return false
		}
	}

	return true
}

func equalSecrets(
	a tacvarsenvironmentrecord.EnvironmentRecord,
	b tacvarsenvironmentrecord.EnvironmentRecord,
) bool {
	var valuesA map[tacvarsenvironmentrecord.EnvironmentID]environmentvalue.ValueItem
	var valuesB map[tacvarsenvironmentrecord.EnvironmentID]environmentvalue.ValueItem

	if a.ValueItems != nil {
		valuesA = *a.ValueItems
	}

	if b.ValueItems != nil {
		valuesB = *b.ValueItems
	}

	if len(valuesA) != len(valuesB) {
		return false
	}

	for envID, valueA := range valuesA {
		valueB, exists := valuesB[envID]
		if !exists {
			return false
		}

		if valueA.Object == nil || valueB.Object == nil {
			if valueA.Object != valueB.Object {
				return false
			}
			continue
		}

		if valueA.Object.ID != valueB.Object.ID ||
			valueA.Object.Value != valueB.Object.Value ||
			valueA.Object.RenewalPeriod != valueB.Object.RenewalPeriod ||
			!valueA.Object.LastRenewedAt.Equal(valueB.Object.LastRenewedAt) ||
			operationValue(valueA.Operation) != operationValue(valueB.Operation) {
			return false
		}
	}

	return true
}

func validateItems(
	items []tacvarsenvironmentrecord.EnvironmentRecord,
) error {
	seen := make(map[string]bool)

	for _, item := range items {
		if isDeleted(item) {
			continue
		}

		if item.Object == nil {
			return fmt.Errorf("variable is invalid")
		}

		name := strings.TrimSpace(item.Object.Name)

		if name == "" {
			return fmt.Errorf("variable name cannot be empty")
		}

		if seen[name] {
			return fmt.Errorf("duplicate variable name: %s", name)
		}

		seen[name] = true
	}

	return nil
}
