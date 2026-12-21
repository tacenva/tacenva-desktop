package environment

import (
	"github.com/tacenva/tacenva-core/entity"
	"github.com/tacenva/tacenva-services/app/environmentrecord"
	tacvarsentity "github.com/tacenva/tacvars-core/entity"
	"github.com/tacenva/tacvars-core/environmentkey"
	"github.com/tacenva/tacvars-core/environmentvalue"
)

func (s *Screen) environmentName(id string) string {
	if id == string(environmentrecord.LocalEnvironmentID) {
		return "Local"
	}

	for _, env := range s.environments {
		if env.ID == id {
			return env.Name
		}
	}

	return id
}

func syncOperation(operation entity.SyncOperation) *entity.SyncOperation {
	return &operation
}

func operationValue(
	operation *entity.SyncOperation,
) entity.SyncOperation {
	if operation == nil {
		return ""
	}

	return *operation
}

func changedOperation(
	current *entity.SyncOperation,
) *entity.SyncOperation {
	if current != nil && *current == entity.OperationCreate {
		return current
	}

	return syncOperation(entity.OperationUpdate)
}

func isDeleted(item environmentrecord.EnvironmentRecord) bool {
	return item.KeyItem != nil &&
		item.Operation != nil &&
		*item.Operation == entity.OperationDelete
}

func newLocalItem() environmentrecord.EnvironmentRecord {
	return environmentrecord.EnvironmentRecord{
		KeyItem: &environmentkey.KeyItem{
			Operation: syncOperation(entity.OperationCreate),
		},
		ValueItems: &map[environmentrecord.EnvironmentID]environmentvalue.ValueItem{},
	}
}

func ensureItemEntity(item *environmentrecord.EnvironmentRecord) {
	if item == nil {
		return
	}

	if item.KeyItem == nil {
		item.KeyItem = &environmentkey.KeyItem{}
	}

	if item.Object == nil {
		item.Object = &tacvarsentity.EnvironmentKey{}
	}
}

func itemOrder(item environmentrecord.EnvironmentRecord) int {
	if item.Object != nil {
		return item.Object.Order
	}

	return 0
}

func cloneItems(
	items []environmentrecord.EnvironmentRecord,
) []environmentrecord.EnvironmentRecord {
	result := make([]environmentrecord.EnvironmentRecord, len(items))

	for i, item := range items {
		result[i] = cloneItem(item)
	}

	return result
}

func cloneItem(
	item environmentrecord.EnvironmentRecord,
) environmentrecord.EnvironmentRecord {
	result := item

	if item.KeyItem != nil {
		keyItem := *item.KeyItem

		if item.Object != nil {
			key := *item.Object
			result.Object = &key
		}

		if item.Operation != nil {
			operation := *item.Operation
			keyItem.Operation = &operation
		}

		result.KeyItem = &keyItem
	}

	if item.ValueItems != nil {
		values := make(
			map[environmentrecord.EnvironmentID]environmentvalue.ValueItem,
			len(*item.ValueItems),
		)

		for id, valueItem := range *item.ValueItems {
			clonedValueItem := valueItem

			if valueItem.Object != nil {
				value := *valueItem.Object
				clonedValueItem.Object = &value
			}

			if valueItem.Operation != nil {
				operation := *valueItem.Operation
				clonedValueItem.Operation = &operation
			}

			values[id] = clonedValueItem
		}

		result.ValueItems = &values
	}

	return result
}

func normalizeItems(
	items []environmentrecord.EnvironmentRecord,
) []environmentrecord.EnvironmentRecord {
	result := make([]environmentrecord.EnvironmentRecord, 0, len(items))

	for _, item := range items {
		if isDeleted(item) {
			continue
		}

		if item.KeyItem != nil {
			item.Operation = nil
		}

		if item.ValueItems != nil {
			for environmentID, valueItem := range *item.ValueItems {
				valueItem.Operation = nil
				(*item.ValueItems)[environmentID] = valueItem
			}
		}

		result = append(result, item)
	}

	return result
}
