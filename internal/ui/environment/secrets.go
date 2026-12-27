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
	tacvarsenvironmentrecord "github.com/tacenva/tacvars-core/environmentrecord"
	"github.com/tacenva/tacvars-core/environmentvalue"
)

func (s *Screen) secretValue(
	item tacvarsenvironmentrecord.EnvironmentRecord,
	environmentID string,
) string {
	if item.ValueItems == nil || *item.ValueItems == nil {
		return ""
	}

	valueItem, exists := (*item.ValueItems)[environmentID]
	if !exists || valueItem.Object == nil {
		return ""
	}

	if valueItem.Operation != nil &&
		*valueItem.Operation == entity.OperationDelete {
		return ""
	}

	return valueItem.Object.Value
}

func (s *Screen) setSecretValue(
	item *tacvarsenvironmentrecord.EnvironmentRecord,
	environmentID string,
	value string,
) {
	if item == nil || isDeleted(*item) {
		return
	}

	ensureItemEntity(item)
	ensureValueItems(item)

	valueItem, exists := (*item.ValueItems)[environmentID]

	if exists && valueItem.Object != nil {
		if valueItem.Operation != nil &&
			*valueItem.Operation == entity.OperationDelete {
			return
		}

		if valueItem.Object.Value == value {
			return
		}

		valueItem.Object.Value = value
		valueItem.Operation = changedOperation(valueItem.Operation)

		if valueItem.Object.RenewalPeriod > 0 && value != "" {
			valueItem.Object.LastRenewedAt = time.Now()
		}

		(*item.ValueItems)[environmentID] = valueItem
		return
	}

	// Jangan membuat record kosong untuk value yang memang kosong.
	if value == "" {
		return
	}

	(*item.ValueItems)[environmentID] = environmentvalue.ValueItem{
		Object: &tacvarsentity.EnvironmentValue{
			Value: value,
		},
		Operation: syncOperation(entity.OperationCreate),
	}
}

func ensureValueItems(item *tacvarsenvironmentrecord.EnvironmentRecord) {
	if item.ValueItems == nil {
		valueItems := make(
			map[tacvarsenvironmentrecord.EnvironmentID]environmentvalue.ValueItem,
		)
		item.ValueItems = &valueItems
	}

	if *item.ValueItems == nil {
		*item.ValueItems = make(
			map[tacvarsenvironmentrecord.EnvironmentID]environmentvalue.ValueItem,
		)
	}
}

func (s *Screen) renewalValue(
	row *variableRow,
	environmentID string,
) (tacvarsentity.EnvironmentValue, bool) {
	if row == nil ||
		row.item.ValueItems == nil ||
		*row.item.ValueItems == nil {
		return tacvarsentity.EnvironmentValue{}, false
	}

	valueItem, exists := (*row.item.ValueItems)[environmentID]
	if !exists || valueItem.Object == nil {
		return tacvarsentity.EnvironmentValue{}, false
	}

	if valueItem.Operation != nil &&
		*valueItem.Operation == entity.OperationDelete {
		return tacvarsentity.EnvironmentValue{}, false
	}

	return *valueItem.Object, true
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
	ensureValueItems(&row.item)

	entry := row.valueEntry[environmentID]
	if entry == nil {
		return
	}

	valueItem, exists := (*row.item.ValueItems)[environmentID]

	if exists && valueItem.Object != nil {
		if valueItem.Operation != nil &&
			*valueItem.Operation == entity.OperationDelete {
			return
		}

		if valueItem.Object.RenewalPeriod == period {
			return
		}

		valueItem.Object.RenewalPeriod = period
		valueItem.Operation = changedOperation(valueItem.Operation)

		if period > 0 && valueItem.Object.LastRenewedAt.IsZero() {
			valueItem.Object.LastRenewedAt = time.Now()
		}

		(*row.item.ValueItems)[environmentID] = valueItem
		return
	}

	// Renewal settings can exist even if the value is empty.
	value := &tacvarsentity.EnvironmentValue{
		Value:         entry.Text,
		RenewalPeriod: period,
	}

	if period > 0 {
		value.LastRenewedAt = time.Now()
	}

	(*row.item.ValueItems)[environmentID] = environmentvalue.ValueItem{
		Object:    value,
		Operation: syncOperation(entity.OperationCreate),
	}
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
