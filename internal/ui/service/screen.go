package service

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	tacenvaentity "github.com/tacenva/tacenva-core/entity"
	"github.com/tacenva/tacenva-desktop/internal/ui/loading"
	"github.com/tacenva/tacenva-services/app"
	serviceServicePackage "github.com/tacenva/tacenva-services/app/service"
	"github.com/tacenva/tacenva-services/app/sourceoftruth"
	coreApp "github.com/tacenva/tacvars-core/app"
	tacvarsentity "github.com/tacenva/tacvars-core/entity"
)

type Screen struct {
	Content fyne.CanvasObject
}

func New(
	window fyne.Window,
	appDeps *app.Deps,
	context *app.Context,
	coreService *coreApp.Services,
	sotService *sourceoftruth.Service,
) *Screen {
	serviceService := serviceServicePackage.NewService(
		appDeps,
		context,
		coreService.Service,
		sotService,
	)

	isWriter := context.SelectedSot.Auth.Level.AllowsWrite()

	loadAccessGroups := func(refresh bool) ([]tacenvaentity.AccessGroup, error) {
		return serviceService.AllAccessGroup(refresh)
	}

	var searchTimer *time.Timer

	search := widget.NewEntry()
	search.SetPlaceHolder("Search service...")

	allServices := make([]tacvarsentity.Service, 0)
	filteredServices := make([]tacvarsentity.Service, 0)

	var entryList *widget.List
	var syncButton *widget.Button
	var forceResyncButton *widget.Button
	var reloadButton *widget.Button
	var newEntryButton *widget.Button
	var serviceContent fyne.CanvasObject

	needSyncState := false
	busy := false
	listLoading := true

	var stateMu sync.Mutex

	getOperationState := func() (bool, bool) {
		stateMu.Lock()
		defer stateMu.Unlock()

		return busy, listLoading
	}

	filterService := func(
		services []tacvarsentity.Service,
		query string,
	) []tacvarsentity.Service {
		query = strings.ToLower(strings.TrimSpace(query))

		if query == "" {
			return append([]tacvarsentity.Service(nil), services...)
		}

		filtered := make([]tacvarsentity.Service, 0)

		for _, item := range services {
			if strings.Contains(strings.ToLower(item.Name), query) {
				filtered = append(filtered, item)
			}
		}

		return filtered
	}

	updateActionStates := func() {
		currentBusy, currentLoading := getOperationState()
		actionsEnabled := !currentBusy && !currentLoading

		if syncButton != nil {
			if actionsEnabled && needSyncState {
				syncButton.Enable()
			} else {
				syncButton.Disable()
			}
		}

		if forceResyncButton != nil {
			if actionsEnabled {
				forceResyncButton.Enable()
			} else {
				forceResyncButton.Disable()
			}
		}

		if newEntryButton != nil {
			if actionsEnabled && isWriter {
				newEntryButton.Enable()
			} else {
				newEntryButton.Disable()
			}
		}

		if entryList != nil {
			entryList.Refresh()
		}
	}

	content := container.NewMax()
	loadingView := loading.New("Loading services...")

	applyService := func(
		services []tacvarsentity.Service,
		needSync bool,
	) {
		allServices = append(
			[]tacvarsentity.Service(nil),
			services...,
		)

		filteredServices = filterService(
			allServices,
			search.Text,
		)

		needSyncState = needSync

		updateActionStates()

		entryList.UnselectAll()
		entryList.Refresh()
	}

	var reload func()

	reload = func() {
		stateMu.Lock()

		if listLoading || busy {
			stateMu.Unlock()
			return
		}

		listLoading = true
		stateMu.Unlock()

		updateActionStates()

		go func() {
			updatedServices, needSync, err := serviceService.List()

			fyne.Do(func() {
				stateMu.Lock()
				listLoading = false
				stateMu.Unlock()

				if err != nil && updatedServices == nil {
					loadingView.Show(serviceContent)
					updateActionStates()
					dialog.ShowError(err, window)
					return
				}

				applyService(updatedServices, needSync)
				loadingView.Show(serviceContent)

				if err != nil {
					dialog.ShowError(err, window)
				}
			})
		}()
	}

	runOperation := func(
		message string,
		operation func() error,
		onSuccess func(),
	) {
		stateMu.Lock()

		if busy || listLoading {
			stateMu.Unlock()
			return
		}

		busy = true
		stateMu.Unlock()

		updateActionStates()

		runWithLoading(
			window,
			message,
			operation,
			onSuccess,
			func() {
				stateMu.Lock()
				busy = false
				stateMu.Unlock()

				updateActionStates()
			},
			nil,
		)
	}

	if context.IsRemote {
		syncButton = widget.NewButtonWithIcon(
			"Sync",
			theme.ViewRefreshIcon(),
			func() {
				currentBusy, currentLoading := getOperationState()

				if currentBusy || currentLoading {
					return
				}

				runOperation(
					"Syncing Services...",
					func() error {
						return serviceService.SyncService()
					},
					func() {
						reload()
					},
				)
			},
		)

		forceResyncButton = widget.NewButtonWithIcon(
			"",
			theme.MenuDropDownIcon(),
			func() {
				currentBusy, currentLoading := getOperationState()

				if currentBusy || currentLoading {
					return
				}

				menu := fyne.NewMenu(
					"",
					fyne.NewMenuItem(
						"Force Resync",
						func() {
							dialog.ShowConfirm(
								"Force Resync",
								"Local replica service data and sync history will be deleted and downloaded again from the Source of Truth. Continue?",
								func(ok bool) {
									if !ok {
										return
									}

									currentBusy, currentLoading := getOperationState()

									if currentBusy || currentLoading {
										return
									}

									runOperation(
										"Force Resyncing Services...",
										func() error {
											return serviceService.ForceResync()
										},
										func() {
											dialog.ShowInformation(
												"Success",
												"Services successfully resynchronized.",
												window,
											)

											reload()
										},
									)
								},
								window,
							)
						},
					),
				)

				popup := widget.NewPopUpMenu(
					menu,
					window.Canvas(),
				)

				position := fyne.CurrentApp().Driver().AbsolutePositionForObject(
					forceResyncButton,
				)

				position.Y += forceResyncButton.Size().Height

				popup.ShowAtPosition(position)
			},
		)
	} else {
		reloadButton = widget.NewButtonWithIcon(
			"Reload",
			theme.ViewRefreshIcon(),
			func() {
				reload()
			},
		)
	}

	openServiceForm := func(
		selectedService *tacvarsentity.Service,
		onSave func(*tacvarsentity.Service, []string),
	) {
		currentBusy, currentLoading := getOperationState()

		if currentBusy || currentLoading {
			return
		}

		go func() {
			groups, err := loadAccessGroups(false)

			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, window)
					return
				}

				showForm(
					window,
					selectedService,
					context.SelectedSot.AccessGroup.ID,
					groups,
					loadAccessGroups,
					onSave,
				)
			})
		}()
	}

	entryList = widget.NewList(
		func() int {
			return len(filteredServices)
		},
		func() fyne.CanvasObject {
			name := widget.NewLabel("")
			updatedAt := widget.NewLabel("")

			updatedAt.TextStyle = fyne.TextStyle{
				Italic: true,
			}

			name.Wrapping = fyne.TextWrapBreak

			nameCell := container.NewBorder(
				nil,
				nil,
				nil,
				nil,
				name,
			)

			dateCell := container.NewBorder(
				nil,
				nil,
				nil,
				nil,
				updatedAt,
			)

			if !isWriter {
				return container.NewGridWithColumns(
					2,
					nameCell,
					dateCell,
				)
			}

			updateButton := widget.NewButtonWithIcon(
				"",
				theme.DocumentCreateIcon(),
				nil,
			)

			deleteButton := widget.NewButtonWithIcon(
				"",
				theme.DeleteIcon(),
				nil,
			)

			actions := container.NewVBox(
				container.NewHBox(
					updateButton,
					deleteButton,
				),
			)

			actionCell := container.NewBorder(
				nil,
				nil,
				nil,
				actions,
				nil,
			)

			return container.NewGridWithColumns(
				3,
				nameCell,
				dateCell,
				actionCell,
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(filteredServices) {
				return
			}

			selected := filteredServices[id]

			row, ok := obj.(*fyne.Container)
			if !ok || len(row.Objects) < 2 {
				return
			}

			nameCell, ok := row.Objects[0].(*fyne.Container)
			if !ok || len(nameCell.Objects) == 0 {
				return
			}

			dateCell, ok := row.Objects[1].(*fyne.Container)
			if !ok || len(dateCell.Objects) == 0 {
				return
			}

			name, ok := nameCell.Objects[0].(*widget.Label)
			if !ok {
				return
			}

			updatedAt, ok := dateCell.Objects[0].(*widget.Label)
			if !ok {
				return
			}

			name.SetText(selected.Name)

			updatedAt.SetText(
				selected.UpdatedAt.Format("02 Jan 2006 15:04"),
			)

			if !isWriter {
				obj.Refresh()
				entryList.SetItemHeight(id, obj.MinSize().Height)
				return
			}

			if len(row.Objects) < 3 {
				return
			}

			actionCell, ok := row.Objects[2].(*fyne.Container)
			if !ok || len(actionCell.Objects) == 0 {
				return
			}

			actionsBox, ok := actionCell.Objects[0].(*fyne.Container)
			if !ok || len(actionsBox.Objects) == 0 {
				return
			}

			actions, ok := actionsBox.Objects[0].(*fyne.Container)
			if !ok || len(actions.Objects) < 2 {
				return
			}

			updateButton, ok := actions.Objects[0].(*widget.Button)
			if !ok {
				return
			}

			deleteButton, ok := actions.Objects[1].(*widget.Button)
			if !ok {
				return
			}

			currentBusy, currentLoading := getOperationState()
			actionsEnabled := !currentBusy && !currentLoading

			if actionsEnabled {
				updateButton.Enable()
				deleteButton.Enable()
			} else {
				updateButton.Disable()
				deleteButton.Disable()
			}

			updateButton.OnTapped = func() {
				currentBusy, currentLoading := getOperationState()

				if currentBusy || currentLoading {
					return
				}

				selectedService := selected

				openServiceForm(
					&selectedService,
					func(
						updated *tacvarsentity.Service,
						groupIDs []string,
					) {
						updated.GroupIDs = groupIDs

						runOperation(
							"Saving Service changes...",
							func() error {
								return serviceService.UpdateService(updated)
							},
							func() {
								dialog.ShowInformation(
									"Success",
									"Service successfully updated.",
									window,
								)

								reload()
							},
						)
					},
				)
			}

			deleteButton.OnTapped = func() {
				currentBusy, currentLoading := getOperationState()

				if currentBusy || currentLoading {
					return
				}

				dialog.ShowConfirm(
					"Delete Service",
					"Service \""+selected.Name+"\" will be deleted. Continue?",
					func(ok bool) {
						if !ok {
							return
						}

						currentBusy, currentLoading := getOperationState()

						if currentBusy || currentLoading {
							dialog.ShowInformation(
								"Offline",
								"Connection is unavailable. The deletion has been canceled.",
								window,
							)
							return
						}

						runOperation(
							"Deleting Service...",
							func() error {
								return serviceService.DeleteService(&selected)
							},
							func() {
								dialog.ShowInformation(
									"Success",
									"Service successfully deleted.",
									window,
								)

								reload()
							},
						)
					},
					window,
				)
			}

			obj.Refresh()
			entryList.SetItemHeight(id, obj.MinSize().Height)
		},
	)

	if isWriter {
		newEntryButton = widget.NewButtonWithIcon(
			"New",
			theme.ContentAddIcon(),
			func() {
				currentBusy, currentLoading := getOperationState()

				if currentBusy || currentLoading {
					return
				}

				openServiceForm(
					nil,
					func(
						newService *tacvarsentity.Service,
						groupIDs []string,
					) {
						runOperation(
							"Creating Service...",
							func() error {
								return serviceService.CreateService(
									newService.Name,
									groupIDs,
								)
							},
							func() {
								dialog.ShowInformation(
									"Success",
									"Service successfully created.",
									window,
								)

								reload()
							},
						)
					},
				)
			},
		)
	}

	toolbarButtons := make([]fyne.CanvasObject, 0, 2)

	if context.IsRemote {
		toolbarButtons = append(
			toolbarButtons,
			container.NewHBox(
				syncButton,
				forceResyncButton,
			),
		)
	} else {
		toolbarButtons = append(
			toolbarButtons,
			reloadButton,
		)
	}

	if isWriter {
		toolbarButtons = append(
			toolbarButtons,
			newEntryButton,
		)
	}

	toolbar := container.NewBorder(
		nil,
		nil,
		nil,
		container.NewHBox(toolbarButtons...),
		search,
	)

	sectionTitle := canvas.NewText(
		"Services",
		theme.Color(theme.ColorNameForeground),
	)

	sectionTitle.TextSize = 20
	sectionTitle.TextStyle.Bold = true

	nameHeader := widget.NewLabelWithStyle(
		"Name",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	updatedAtHeader := widget.NewLabelWithStyle(
		"Last Updated",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	var listHeader fyne.CanvasObject

	if isWriter {
		listHeader = container.NewGridWithColumns(
			3,
			nameHeader,
			updatedAtHeader,
			widget.NewLabel(""),
		)
	} else {
		listHeader = container.NewGridWithColumns(
			2,
			nameHeader,
			updatedAtHeader,
		)
	}

	sectionTitleContainer := container.NewPadded(sectionTitle)

	serviceHeader := container.NewVBox(
		sectionTitleContainer,
		container.NewGridWrap(
			fyne.NewSize(1, 8),
			widget.NewLabel(""),
		),
		toolbar,
		listHeader,
	)

	serviceContent = container.NewBorder(
		serviceHeader,
		nil,
		nil,
		nil,
		entryList,
	)

	content.Objects = []fyne.CanvasObject{
		loadingView.Content,
	}

	search.OnChanged = func(query string) {
		if searchTimer != nil {
			searchTimer.Stop()
		}

		searchTimer = time.AfterFunc(
			200*time.Millisecond,
			func() {
				filtered := filterService(
					allServices,
					query,
				)

				fyne.Do(func() {
					filteredServices = filtered
					entryList.UnselectAll()
					entryList.Refresh()
				})
			},
		)
	}

	go func() {
		updatedServices, needSync, err := serviceService.List()

		fyne.Do(func() {
			stateMu.Lock()
			listLoading = false
			stateMu.Unlock()

			if err != nil && updatedServices == nil {
				applyService(allServices, false)
				loadingView.Show(serviceContent)
				updateActionStates()
				dialog.ShowError(err, window)
				return
			}

			applyService(updatedServices, needSync)
			loadingView.Show(serviceContent)

			if err != nil {
				dialog.ShowError(err, window)
			}
		})
	}()

	return &Screen{
		Content: content,
	}
}

type environmentDraft struct {
	Name     string
	GroupIDs map[string]bool
}

func showForm(
	window fyne.Window,
	selectedService *tacvarsentity.Service,
	userGroupID string,
	groups []tacenvaentity.AccessGroup,
	loadGroups func(bool) ([]tacenvaentity.AccessGroup, error),
	onSave func(*tacvarsentity.Service, []string),
) {
	isEdit := selectedService != nil

	var currentService tacvarsentity.Service
	if isEdit {
		currentService = *selectedService
	}

	nameEntry := widget.NewEntry()
	nameEntry.SetText(currentService.Name)
	nameEntry.SetPlaceHolder("Enter service name")

	selectedGroups := make(map[string]bool)

	if isEdit {
		for _, id := range currentService.GroupIDs {
			selectedGroups[id] = true
		}
	}

	if userGroupID != "" {
		selectedGroups[userGroupID] = true
	}

	environmentDrafts := make([]environmentDraft, 0)

	getSelectedGroupIDs := func() []string {
		ids := make([]string, 0)

		for id, selected := range selectedGroups {
			if selected {
				ids = append(ids, id)
			}
		}

		sort.Strings(ids)
		return ids
	}

	getEnvironmentGroupCount := func(environment environmentDraft) int {
		count := 0

		for _, selected := range environment.GroupIDs {
			if selected {
				count++
			}
		}

		return count
	}

	environmentUsesGroup := func(groupID string) bool {
		for _, environment := range environmentDrafts {
			if environment.GroupIDs[groupID] {
				return true
			}
		}

		return false
	}

	getGroupName := func(groupID string) string {
		for _, group := range groups {
			if group.ID == groupID {
				return group.Name
			}
		}

		return ""
	}

	// Access tab

	groupSearch := widget.NewEntry()
	groupSearch.SetPlaceHolder("Search groups...")

	groupList := container.NewVBox()
	groupSummary := widget.NewLabel("")

	var updateGroupList func(string)
	var updateEnvironmentList func()

	updateGroupSummary := func() {
		groupSummary.SetText(
			fmt.Sprintf("%d groups selected", len(getSelectedGroupIDs())),
		)
	}

	updateGroupList = func(query string) {
		query = strings.ToLower(strings.TrimSpace(query))
		groupList.Objects = nil

		for _, group := range groups {
			if query != "" &&
				!strings.Contains(strings.ToLower(group.Name), query) {
				continue
			}

			groupID := group.ID

			check := widget.NewCheck(group.Name, nil)
			check.SetChecked(selectedGroups[groupID])

			check.OnChanged = func(checked bool) {
				if groupID == userGroupID {
					selectedGroups[groupID] = true
					return
				}

				if checked {
					selectedGroups[groupID] = true
					updateGroupSummary()

					if updateEnvironmentList != nil {
						updateEnvironmentList()
					}
					return
				}

				if environmentUsesGroup(groupID) {
					dialog.ShowConfirm(
						"Remove Group",
						"This group is assigned to one or more environments. "+
							"Removing it will also remove it from those environments. Continue?",
						func(ok bool) {
							if !ok {
								updateGroupList(groupSearch.Text)
								return
							}

							delete(selectedGroups, groupID)

							for i := range environmentDrafts {
								delete(environmentDrafts[i].GroupIDs, groupID)
							}

							updateGroupList(groupSearch.Text)
							updateGroupSummary()

							if updateEnvironmentList != nil {
								updateEnvironmentList()
							}
						},
						window,
					)
					return
				}

				delete(selectedGroups, groupID)
				updateGroupSummary()

				if updateEnvironmentList != nil {
					updateEnvironmentList()
				}
			}

			if groupID == userGroupID {
				check.Disable()
			}

			groupList.Add(check)
		}

		groupList.Refresh()
	}

	groupSearch.OnChanged = updateGroupList

	selectAllButton := widget.NewButton(
		"Select All",
		func() {
			query := strings.ToLower(strings.TrimSpace(groupSearch.Text))

			for _, group := range groups {
				if query == "" ||
					strings.Contains(strings.ToLower(group.Name), query) {
					selectedGroups[group.ID] = true
				}
			}

			if userGroupID != "" {
				selectedGroups[userGroupID] = true
			}

			updateGroupList(groupSearch.Text)
			updateGroupSummary()

			if updateEnvironmentList != nil {
				updateEnvironmentList()
			}
		},
	)

	deselectAllButton := widget.NewButton(
		"Deselect All",
		func() {
			query := strings.ToLower(strings.TrimSpace(groupSearch.Text))

			for _, group := range groups {
				if group.ID == userGroupID {
					continue
				}

				if query != "" &&
					!strings.Contains(strings.ToLower(group.Name), query) {
					continue
				}

				if environmentUsesGroup(group.ID) {
					continue
				}

				delete(selectedGroups, group.ID)
			}

			if userGroupID != "" {
				selectedGroups[userGroupID] = true
			}

			updateGroupList(groupSearch.Text)
			updateGroupSummary()

			if updateEnvironmentList != nil {
				updateEnvironmentList()
			}
		},
	)

	refreshButton := widget.NewButtonWithIcon(
		"Refresh",
		theme.ViewRefreshIcon(),
		nil,
	)

	refreshButton.OnTapped = func() {
		refreshButton.Disable()

		go func() {
			updatedGroups, err := loadGroups(true)

			fyne.Do(func() {
				refreshButton.Enable()

				if err != nil {
					dialog.ShowError(err, window)
					return
				}

				groups = updatedGroups
				updateGroupList(groupSearch.Text)

				if updateEnvironmentList != nil {
					updateEnvironmentList()
				}
			})
		}()
	}

	groupToolbar := container.NewBorder(
		nil,
		nil,
		nil,
		container.NewHBox(
			selectAllButton,
			deselectAllButton,
			refreshButton,
		),
		groupSearch,
	)

	groupScroll := container.NewVScroll(groupList)
	groupScroll.SetMinSize(fyne.NewSize(700, 400))

	groupContent := container.NewBorder(
		container.NewVBox(
			widget.NewLabelWithStyle(
				"Service Groups",
				fyne.TextAlignLeading,
				fyne.TextStyle{Bold: true},
			),
			widget.NewLabel(
				"Select the groups that are allowed to access this service.",
			),
			groupToolbar,
			widget.NewSeparator(),
		),
		container.NewPadded(groupSummary),
		nil,
		nil,
		groupScroll,
	)

	// Environment editor dialog

	editEnvironment := func(index int) {
		if index < 0 || index >= len(environmentDrafts) {
			return
		}

		draft := environmentDraft{
			Name:     environmentDrafts[index].Name,
			GroupIDs: make(map[string]bool),
		}

		for id, selected := range environmentDrafts[index].GroupIDs {
			draft.GroupIDs[id] = selected
		}

		environmentNameEntry := widget.NewEntry()
		environmentNameEntry.SetText(draft.Name)
		environmentNameEntry.SetPlaceHolder("Enter environment name")

		groupChecks := container.NewVBox()

		availableGroupIDs := getSelectedGroupIDs()

		if len(availableGroupIDs) == 0 {
			groupChecks.Add(
				widget.NewLabel("No service groups selected."),
			)
		}

		for _, groupID := range availableGroupIDs {
			groupName := getGroupName(groupID)
			if groupName == "" {
				continue
			}

			id := groupID

			check := widget.NewCheck(
				groupName,
				func(checked bool) {
					if checked {
						draft.GroupIDs[id] = true
					} else {
						delete(draft.GroupIDs, id)
					}
				},
			)

			check.SetChecked(draft.GroupIDs[id])
			groupChecks.Add(check)
		}

		groupScroll := container.NewVScroll(groupChecks)
		groupScroll.SetMinSize(fyne.NewSize(420, 240))

		editorContent := container.NewVBox(
			widget.NewLabelWithStyle(
				"Environment Name",
				fyne.TextAlignLeading,
				fyne.TextStyle{Bold: true},
			),
			environmentNameEntry,
			widget.NewSeparator(),
			widget.NewLabelWithStyle(
				"Access Groups",
				fyne.TextAlignLeading,
				fyne.TextStyle{Bold: true},
			),
			widget.NewLabel(
				"Only groups selected in the service are available here.",
			),
			groupScroll,
		)

		editorContainer := container.NewGridWrap(
			fyne.NewSize(480, 390),
			editorContent,
		)

		dialog.ShowCustomConfirm(
			"Edit Environment",
			"Save",
			"Cancel",
			editorContainer,
			func(ok bool) {
				if !ok {
					return
				}

				environmentDrafts[index].Name = strings.TrimSpace(environmentNameEntry.Text)
				environmentDrafts[index].GroupIDs = draft.GroupIDs

				updateEnvironmentList()
			},
			window,
		)
	}

	// Environments tab

	environmentList := container.NewVBox()

	updateEnvironmentList = func() {
		environmentList.Objects = nil

		if len(environmentDrafts) == 0 {
			emptyState := container.NewCenter(
				container.NewVBox(
					widget.NewLabelWithStyle(
						"No environments yet",
						fyne.TextAlignCenter,
						fyne.TextStyle{Bold: true},
					),
					widget.NewLabel(
						"Add a environment to organize your environment variables and secrets.",
					),
				),
			)

			environmentList.Add(
				container.NewGridWrap(
					fyne.NewSize(680, 180),
					emptyState,
				),
			)

			environmentList.Refresh()
			return
		}

		for i := range environmentDrafts {
			index := i
			environment := environmentDrafts[index]

			environmentName := strings.TrimSpace(environment.Name)
			if environmentName == "" {
				environmentName = "Untitled Environment"
			}

			groupNames := make([]string, 0)

			for _, groupID := range getSelectedGroupIDs() {
				if environment.GroupIDs[groupID] {
					name := getGroupName(groupID)
					if name != "" {
						groupNames = append(groupNames, name)
					}
				}
			}

			groupDescription := "No groups assigned"

			if len(groupNames) > 0 {
				groupDescription = strings.Join(groupNames, ", ")
			}

			nameLabel := widget.NewLabelWithStyle(
				environmentName,
				fyne.TextAlignLeading,
				fyne.TextStyle{Bold: true},
			)

			descriptionLabel := widget.NewLabel(groupDescription)
			descriptionLabel.Wrapping = fyne.TextWrapWord

			countLabel := widget.NewLabel(
				fmt.Sprintf("%d groups", getEnvironmentGroupCount(environment)),
			)

			editButton := widget.NewButtonWithIcon(
				"",
				theme.DocumentCreateIcon(),
				func() {
					editEnvironment(index)
				},
			)

			deleteButton := widget.NewButtonWithIcon(
				"",
				theme.DeleteIcon(),
				func() {
					dialog.ShowConfirm(
						"Delete Environment",
						"Delete environment \""+environmentDrafts[index].Name+"\"?",
						func(ok bool) {
							if !ok {
								return
							}

							environmentDrafts = append(
								environmentDrafts[:index],
								environmentDrafts[index+1:]...,
							)

							updateEnvironmentList()
						},
						window,
					)
				},
			)

			actions := container.NewHBox(
				editButton,
				deleteButton,
			)

			details := container.NewVBox(
				nameLabel,
				descriptionLabel,
			)

			row := container.NewBorder(
				nil,
				nil,
				nil,
				container.NewVBox(
					countLabel,
					actions,
				),
				details,
			)

			environmentList.Add(
				container.NewPadded(row),
			)

			if index < len(environmentDrafts)-1 {
				environmentList.Add(widget.NewSeparator())
			}
		}

		environmentList.Refresh()
	}

	addEnvironmentButton := widget.NewButtonWithIcon(
		"Add Environment",
		theme.ContentAddIcon(),
		func() {
			environmentDrafts = append(
				environmentDrafts,
				environmentDraft{
					Name:     "",
					GroupIDs: make(map[string]bool),
				},
			)

			index := len(environmentDrafts) - 1
			editEnvironment(index)
		},
	)

	environmentHeader := container.NewBorder(
		nil,
		nil,
		nil,
		addEnvironmentButton,
		container.NewVBox(
			widget.NewLabelWithStyle(
				"Service Environments",
				fyne.TextAlignLeading,
				fyne.TextStyle{Bold: true},
			),
			widget.NewLabel(
				"Each environment can have its own access groups.",
			),
		),
	)

	environmentScroll := container.NewVScroll(environmentList)

	environmentContent := container.NewBorder(
		environmentHeader,
		nil,
		nil,
		nil,
		environmentScroll,
	)

	// Tabs

	tabs := container.NewAppTabs(
		container.NewTabItem("Access", groupContent),
		container.NewTabItem("Environments", environmentContent),
	)

	tabs.SetTabLocation(container.TabLocationTop)

	updateGroupList("")
	updateGroupSummary()
	updateEnvironmentList()

	nameSection := container.NewVBox(
		widget.NewLabelWithStyle(
			"Service Name",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
		nameEntry,
		widget.NewSeparator(),
	)

	formContent := container.NewBorder(
		nameSection,
		nil,
		nil,
		nil,
		tabs,
	)

	formContainer := container.NewGridWrap(
		fyne.NewSize(900, 650),
		formContent,
	)

	title := "New Service"
	if isEdit {
		title = "Edit Service"
	}

	dialog.ShowCustomConfirm(
		title,
		"Save",
		"Cancel",
		formContainer,
		func(ok bool) {
			if !ok {
				return
			}

			name := strings.TrimSpace(nameEntry.Text)

			if name == "" {
				dialog.ShowInformation(
					"Invalid Input",
					"Service name is required.",
					window,
				)
				return
			}

			if userGroupID != "" {
				selectedGroups[userGroupID] = true
			}

			groupIDs := getSelectedGroupIDs()
			environmentNames := make(map[string]bool)

			for _, environment := range environmentDrafts {
				environmentName := strings.TrimSpace(environment.Name)

				if environmentName == "" {
					dialog.ShowInformation(
						"Invalid Environment",
						"All environments must have a name.",
						window,
					)
					return
				}

				normalizedName := strings.ToLower(environmentName)

				if environmentNames[normalizedName] {
					dialog.ShowInformation(
						"Invalid Environment",
						"Environment names must be unique within a service.",
						window,
					)
					return
				}

				environmentNames[normalizedName] = true

				if getEnvironmentGroupCount(environment) == 0 {
					dialog.ShowInformation(
						"Invalid Environment",
						"Environment \""+environmentName+"\" must have at least one group.",
						window,
					)
					return
				}

				for groupID, selected := range environment.GroupIDs {
					if selected && !selectedGroups[groupID] {
						dialog.ShowInformation(
							"Invalid Environment",
							"Environment groups must be selected from service groups.",
							window,
						)
						return
					}
				}
			}

			currentService.Name = name

			if onSave != nil {
				onSave(&currentService, groupIDs)
			}
		},
		window,
	)
}

func newLabelRow(
	label string,
	content fyne.CanvasObject,
) fyne.CanvasObject {
	return container.New(
		&labelRowLayout{
			labelWidth: 80,
		},
		widget.NewLabel(label),
		content,
	)
}

type labelRowLayout struct {
	labelWidth float32
}

func (l *labelRowLayout) Layout(
	objects []fyne.CanvasObject,
	size fyne.Size,
) {
	if len(objects) < 2 {
		return
	}

	label := objects[0]
	content := objects[1]

	label.Resize(
		fyne.NewSize(
			l.labelWidth,
			size.Height,
		),
	)

	label.Move(fyne.NewPos(0, 0))

	content.Resize(
		fyne.NewSize(
			maxFloat32(0, size.Width-l.labelWidth),
			size.Height,
		),
	)

	content.Move(
		fyne.NewPos(l.labelWidth, 0),
	)
}

func (l *labelRowLayout) MinSize(
	objects []fyne.CanvasObject,
) fyne.Size {
	if len(objects) < 2 {
		return fyne.NewSize(0, 0)
	}

	labelMin := objects[0].MinSize()
	contentMin := objects[1].MinSize()

	return fyne.NewSize(
		l.labelWidth+contentMin.Width,
		maxFloat32(labelMin.Height, contentMin.Height),
	)
}

func maxFloat32(a, b float32) float32 {
	if a > b {
		return a
	}

	return b
}

func runWithLoading(
	window fyne.Window,
	message string,
	operation func() error,
	onSuccess func(),
	onFinished func(),
	onComplete func(),
) {
	loadingDialog := dialog.NewProgressInfinite(
		"Please wait",
		message,
		window,
	)

	loadingDialog.Show()

	go func() {
		err := operation()

		fyne.Do(func() {
			loadingDialog.Hide()

			if onFinished != nil {
				onFinished()
			}

			if err != nil {
				dialog.ShowError(err, window)

				if onComplete != nil {
					onComplete()
				}

				return
			}

			if onSuccess != nil {
				onSuccess()
			}

			if onComplete != nil {
				onComplete()
			}
		})
	}()
}
