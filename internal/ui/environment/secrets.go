package environment

import (
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/tacenva/tacenva-core/entity"
	tacvarsentity "github.com/tacenva/tacvars-core/entity"
	"github.com/tacenva/tacvars-core/servicerecord"
)

func (s *Screen) secretValue(
	item servicerecord.LocalItem,
	environmentID string,
) string {
	if item.Secrets == nil || *item.Secrets == nil {
		return ""
	}

	secrets := (*item.Secrets)[servicerecord.EnvironmentID(environmentID)]

	for _, secret := range secrets {
		if secret.EnvironmentValue == nil {
			continue
		}

		if secret.EnvironmentKeyID == item.ID {
			if secret.Operation != nil &&
				*secret.Operation == entity.OperationDelete {
				return ""
			}

			return secret.Value
		}
	}

	return ""
}

func (s *Screen) setSecretValue(
	item *servicerecord.LocalItem,
	environmentID string,
	value string,
) {
	if item == nil || isDeleted(*item) {
		return
	}

	ensureItemEntity(item)
	ensureSecrets(item)

	envID := servicerecord.EnvironmentID(environmentID)
	list := (*item.Secrets)[envID]

	for i := range list {
		secret := &list[i]

		if secret.EnvironmentValue == nil ||
			secret.EnvironmentKeyID != item.ID {
			continue
		}

		if secret.Operation != nil &&
			*secret.Operation == entity.OperationDelete {
			continue
		}

		if secret.Value == value {
			return
		}

		secret.Value = value
		secret.Operation = changedOperation(secret.Operation)

		if secret.RenewalPeriod > 0 && value != "" {
			secret.LastRenewedAt = time.Now()
		}

		(*item.Secrets)[envID] = list
		return
	}

	// Jangan membuat record kosong untuk value yang memang kosong.
	if value == "" {
		return
	}

	list = append(list, servicerecord.EnvVal{
		EnvironmentValue: &tacvarsentity.EnvironmentValue{
			EnvironmentID:    environmentID,
			EnvironmentKeyID: item.ID,
			Value:            value,
		},
		Operation: syncOperation(entity.OperationCreate),
	})

	(*item.Secrets)[envID] = list
}

func ensureSecrets(item *servicerecord.LocalItem) {
	if item.Secrets == nil {
		secrets := make(
			map[servicerecord.EnvironmentID][]servicerecord.EnvVal,
		)
		item.Secrets = &secrets
	}

	if *item.Secrets == nil {
		*item.Secrets = make(
			map[servicerecord.EnvironmentID][]servicerecord.EnvVal,
		)
	}
}

func (s *Screen) renewalValue(
	row *variableRow,
	environmentID string,
) (tacvarsentity.EnvironmentValue, bool) {
	if row.item.Secrets == nil || *row.item.Secrets == nil {
		return tacvarsentity.EnvironmentValue{}, false
	}

	secrets := (*row.item.Secrets)[servicerecord.EnvironmentID(environmentID)]

	for _, secret := range secrets {
		if secret.EnvironmentValue == nil ||
			secret.EnvironmentKeyID != row.item.ID {
			continue
		}

		if secret.Operation != nil &&
			*secret.Operation == entity.OperationDelete {
			continue
		}

		return *secret.EnvironmentValue, true
	}

	return tacvarsentity.EnvironmentValue{}, false
}

func (s *Screen) setRenewalPeriod(
	row *variableRow,
	environmentID string,
	period time.Duration,
) {
	if row == nil || isDeleted(row.item) {
		return
	}

	ensureItemEntity(&row.item)
	ensureSecrets(&row.item)

	entry := row.valueEntry[environmentID]
	if entry == nil {
		return
	}

	envID := servicerecord.EnvironmentID(environmentID)
	list := (*row.item.Secrets)[envID]

	for i := range list {
		secret := &list[i]

		if secret.EnvironmentValue == nil ||
			secret.EnvironmentKeyID != row.item.ID {
			continue
		}

		if secret.Operation != nil &&
			*secret.Operation == entity.OperationDelete {
			continue
		}

		if secret.RenewalPeriod == period {
			return
		}

		secret.RenewalPeriod = period
		secret.Operation = changedOperation(secret.Operation)

		if period > 0 && secret.LastRenewedAt.IsZero() {
			secret.LastRenewedAt = time.Now()
		}

		(*row.item.Secrets)[envID] = list
		return
	}

	// Renewal settings can exist even if the value is empty.
	value := &tacvarsentity.EnvironmentValue{
		EnvironmentID:    environmentID,
		EnvironmentKeyID: row.item.ID,
		Value:            entry.Text,
		RenewalPeriod:    period,
	}

	if period > 0 {
		value.LastRenewedAt = time.Now()
	}

	list = append(list, servicerecord.EnvVal{
		EnvironmentValue: value,
		Operation:        syncOperation(entity.OperationCreate),
	})

	(*row.item.Secrets)[envID] = list
}

func (s *Screen) showRenewalDialog(
	row *variableRow,
	environmentID string,
) {
	current, exists := s.renewalValue(row, environmentID)

	periodEntry := widget.NewEntry()
	periodEntry.SetPlaceHolder("Leave empty to disable")

	if exists && current.RenewalPeriod > 0 {
		days := int(current.RenewalPeriod / (24 * time.Hour))
		periodEntry.SetText(strconv.Itoa(days))
	}

	unitLabel := widget.NewLabel("days")
	unitLabel.TextStyle = fyne.TextStyle{Italic: true}

	periodContainer := container.NewBorder(
		nil,
		nil,
		nil,
		unitLabel,
		periodEntry,
	)

	form := widget.NewForm(
		widget.NewFormItem("Renewal Period", periodContainer),
	)

	formContainer := container.NewGridWrap(
		fyne.NewSize(420, 150),
		form,
	)

	dialog.ShowCustomConfirm(
		"Renewal Settings",
		"Save",
		"Cancel",
		formContainer,
		func(ok bool) {
			if !ok {
				return
			}

			text := strings.TrimSpace(periodEntry.Text)
			var days int64

			if text != "" {
				parsed, err := strconv.ParseInt(text, 10, 64)
				if err != nil || parsed <= 0 {
					dialog.ShowInformation(
						"Invalid Input",
						"Renewal period must be a positive number of days.",
						s.window,
					)
					return
				}

				const maxRenewalDays = int64(106751)

				if parsed > maxRenewalDays {
					dialog.ShowInformation(
						"Invalid Input",
						"Renewal period is too large.",
						s.window,
					)
					return
				}

				days = parsed
			}

			s.setRenewalPeriod(
				row,
				environmentID,
				time.Duration(days)*24*time.Hour,
			)

			s.markDirty()
			s.buildTable()
		},
		s.window,
	)
}
