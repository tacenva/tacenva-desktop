package environment

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2/dialog"

	"github.com/tacenva/tacenva-core/debug"
	"github.com/tacenva/tacenva-core/entity"
	tacvarsentity "github.com/tacenva/tacvars-core/entity"
	"github.com/tacenva/tacvars-core/servicerecord"
)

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
	return !equalItems(s.collectItems(), s.items)
}

func (s *Screen) collectItems() []servicerecord.LocalItem {
	result := make([]servicerecord.LocalItem, 0, len(s.rows))

	order := 0

	for _, row := range s.rows {
		// Row kosong di bagian bawah bukan data.
		if row.isNew {
			if strings.TrimSpace(row.keyEntry.Text) == "" {
				continue
			}

			item := newLocalItem()
			item.Name = strings.TrimSpace(row.keyEntry.Text)
			item.EnvKey.EnvironmentKey.Order = order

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

		name := strings.TrimSpace(row.keyEntry.Text)
		if name == "" {
			item.Name = ""
			result = append(result, item)
			continue
		}

		ensureItemEntity(&item)

		nameChanged := name != row.item.Name
		orderChanged := item.EnvKey.EnvironmentKey.Order != order

		item.Name = name
		item.EnvKey.EnvironmentKey.Order = order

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
	item *servicerecord.LocalItem,
	row *variableRow,
) {
	if item == nil || row == nil || isDeleted(*item) {
		return
	}

	ensureSecrets(item)

	for id, entry := range row.valueEntry {
		if entry == nil {
			continue
		}

		envID := servicerecord.EnvironmentID(id)
		value := entry.Text
		list := (*item.Secrets)[envID]

		found := false

		for i := range list {
			secret := &list[i]

			if secret.EnvironmentValue == nil ||
				secret.EnvironmentKeyID != item.ID {
				continue
			}

			// Secret yang sudah dihapus tidak boleh dihidupkan kembali
			// hanya karena entry-nya masih ada di UI.
			if secret.Operation != nil &&
				*secret.Operation == entity.OperationDelete {
				found = true
				break
			}

			if secret.Value != value {
				secret.Value = value
				secret.Operation = changedOperation(secret.Operation)

				if secret.RenewalPeriod > 0 && value != "" {
					secret.LastRenewedAt = time.Now()
				}
			}

			found = true
			break
		}

		if !found && value != "" {
			list = append(list, servicerecord.EnvVal{
				EnvironmentValue: &tacvarsentity.EnvironmentValue{
					EnvironmentID:    id,
					EnvironmentKeyID: item.ID,
					Value:            value,
				},
				Operation: syncOperation(entity.OperationCreate),
			})
		}

		(*item.Secrets)[envID] = list
	}
}

func (s *Screen) saveChanges() {
	updated := s.collectItems()

	if err := validateItems(updated); err != nil {
		dialog.ShowError(err, s.window)
		return
	}

	debug.LogJSON("items before save", updated)

	if s.onSave != nil {
		if err := s.onSave(updated); err != nil {
			dialog.ShowError(err, s.window)
			return
		}
	}

	// s.items = cloneItems(normalizeItems(updated))
	s.items = normalizeItems(updated)
	s.dirty = false

	debug.LogJSON("items after save", s.items)

	s.rows = nil
	s.selectedRows = make(map[*variableRow]bool)

	dialog.ShowInformation(
		"Variables",
		"Changes saved successfully.",
		s.window,
	)

	s.showVariables()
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
			a[i].Name != b[i].Name ||
			itemOrder(a[i]) != itemOrder(b[i]) ||
			operationValue(a[i].Operation) != operationValue(b[i].Operation) {
			return false
		}

		if !equalSecrets(a[i], b[i]) {
			return false
		}
	}

	return true
}

func equalSecrets(
	a servicerecord.LocalItem,
	b servicerecord.LocalItem,
) bool {
	if a.Secrets == nil && b.Secrets == nil {
		return true
	}

	if a.Secrets == nil || b.Secrets == nil {
		return false
	}

	if len(*a.Secrets) != len(*b.Secrets) {
		return false
	}

	for envID, secretsA := range *a.Secrets {
		secretsB, exists := (*b.Secrets)[envID]

		if !exists || len(secretsA) != len(secretsB) {
			return false
		}

		for i := range secretsA {
			a := secretsA[i]
			b := secretsB[i]

			if a.ID != b.ID ||
				a.Value != b.Value ||
				a.RenewalPeriod != b.RenewalPeriod ||
				!a.LastRenewedAt.Equal(b.LastRenewedAt) ||
				operationValue(a.Operation) != operationValue(b.Operation) {
				return false
			}
		}
	}

	return true
}

func validateItems(items []servicerecord.LocalItem) error {
	seen := make(map[string]bool)

	for _, item := range items {
		if isDeleted(item) {
			continue
		}

		name := strings.TrimSpace(item.Name)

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
