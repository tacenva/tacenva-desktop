package environment

import (
	"github.com/tacenva/tacenva-core/entity"
	tacenvaentity "github.com/tacenva/tacenva-core/entity"
	tacvarsentity "github.com/tacenva/tacvars-core/entity"
	"github.com/tacenva/tacvars-core/servicerecord"
)

func (s *Screen) environmentName(id string) string {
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
	current *tacenvaentity.SyncOperation,
) *tacenvaentity.SyncOperation {
	if current != nil &&
		*current == tacenvaentity.OperationCreate {
		return current
	}

	operation := tacenvaentity.OperationUpdate
	return &operation
}

func isDeleted(item servicerecord.LocalItem) bool {
	if item.EnvKey == nil {
		return false
	}

	return item.Operation != nil &&
		*item.Operation == tacenvaentity.OperationDelete
}

func newLocalItem() servicerecord.LocalItem {
	return servicerecord.LocalItem{
		EnvKey: &servicerecord.EnvKey{
			EnvironmentKey: &tacvarsentity.EnvironmentKey{},
			Operation:      syncOperation(entity.OperationCreate),
		},
		Secrets: &map[servicerecord.EnvironmentID][]servicerecord.EnvVal{},
	}
}

func ensureItemEntity(item *servicerecord.LocalItem) {
	if item == nil {
		return
	}

	if item.EnvKey == nil {
		item.EnvKey = &servicerecord.EnvKey{}
	}

	if item.EnvKey.EnvironmentKey == nil {
		item.EnvKey.EnvironmentKey = &tacvarsentity.EnvironmentKey{}
	}
}

func itemOrder(item servicerecord.LocalItem) int {
	if item.EnvKey != nil && item.EnvKey.EnvironmentKey != nil {
		return item.EnvKey.EnvironmentKey.Order
	}

	return 0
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

func cloneItem(item servicerecord.LocalItem) servicerecord.LocalItem {
	result := item

	if item.EnvKey != nil {
		envKey := *item.EnvKey

		if item.EnvKey.EnvironmentKey != nil {
			key := *item.EnvKey.EnvironmentKey
			envKey.EnvironmentKey = &key
		}

		if item.EnvKey.Operation != nil {
			operation := *item.EnvKey.Operation
			envKey.Operation = &operation
		}

		result.EnvKey = &envKey
	}

	if item.Secrets != nil {
		secrets := make(
			map[servicerecord.EnvironmentID][]servicerecord.EnvVal,
			len(*item.Secrets),
		)

		for id, list := range *item.Secrets {
			clonedList := make([]servicerecord.EnvVal, len(list))

			for i, secret := range list {
				clonedSecret := secret

				if secret.EnvironmentValue != nil {
					value := *secret.EnvironmentValue
					clonedSecret.EnvironmentValue = &value
				}

				if secret.Operation != nil {
					operation := *secret.Operation
					clonedSecret.Operation = &operation
				}

				clonedList[i] = clonedSecret
			}

			secrets[id] = clonedList
		}

		result.Secrets = &secrets
	}

	return result
}

func normalizeItems(
	items []servicerecord.LocalItem,
) []servicerecord.LocalItem {
	result := make([]servicerecord.LocalItem, 0, len(items))

	for _, item := range items {
		if isDeleted(item) {
			continue
		}

		if item.EnvKey != nil {
			item.Operation = nil
		}

		if item.Secrets != nil && *item.Secrets != nil {
			for environmentID, values := range *item.Secrets {
				for i := range values {
					values[i].Operation = nil
				}

				(*item.Secrets)[environmentID] = values
			}
		}

		result = append(result, item)
	}

	return result
}
