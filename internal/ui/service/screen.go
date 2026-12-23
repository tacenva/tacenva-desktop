package service

import (
	"errors"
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

	"github.com/tacenva/tacenva-desktop/internal/ui/loading"

	tacenvaentity "github.com/tacenva/tacenva-core/entity"
	environmentui "github.com/tacenva/tacenva-desktop/internal/ui/environment"
	"github.com/tacenva/tacenva-services/app"
	environmentservice "github.com/tacenva/tacenva-services/app/environment"
	serviceservice "github.com/tacenva/tacenva-services/app/service"
	"github.com/tacenva/tacenva-services/app/sourceoftruth"
	coreApp "github.com/tacenva/tacvars-core/app"
	tacvarsentity "github.com/tacenva/tacvars-core/entity"
)

type Screen struct {
	Content fyne.CanvasObject
}

type environmentDraft struct {
	ID       string
	Name     string
	GroupIDs map[string]bool
}

func New(
	window fyne.Window,
	appDeps *app.Deps,
	context *app.Context,
	masterKey string,
	coreService *coreApp.Services,
	sotService *sourceoftruth.Service,
) *Screen {
	serviceService := serviceservice.NewService(
		appDeps,
		context,
		coreService.Service,
		sotService,
	)

	environmentService := environmentservice.NewService(
		appDeps,
		context,
		coreService.Environment,
		sotService,
		&masterKey,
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
	environments := make([]tacvarsentity.Environment, 0)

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

		content.Objects = []fyne.CanvasObject{
			loadingView.Content,
		}
		content.Refresh()

		updateActionStates()

		go func() {
			updatedServices, needSync, err := serviceService.List()
			updatedEnvironments, _, environmentErr := environmentService.List()

			fyne.Do(func() {
				stateMu.Lock()
				listLoading = false
				stateMu.Unlock()

				if err != nil && updatedServices == nil {
					applyService(allServices, false)

					content.Objects = []fyne.CanvasObject{
						serviceContent,
					}
					content.Refresh()

					updateActionStates()
					dialog.ShowError(err, window)
					return
				}

				applyService(updatedServices, needSync)

				if environmentErr == nil {
					environments = append(
						[]tacvarsentity.Environment(nil),
						updatedEnvironments...,
					)
				}

				content.Objects = []fyne.CanvasObject{
					serviceContent,
				}
				content.Refresh()

				if err != nil {
					dialog.ShowError(err, window)
				}

				if environmentErr != nil {
					dialog.ShowError(environmentErr, window)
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
					"Syncing Services and Environments...",
					func() error {
						var wg sync.WaitGroup
						var serviceErr, environmentErr error

						wg.Add(2)

						go func() {
							defer wg.Done()
							serviceErr = serviceService.SyncService()
						}()

						go func() {
							defer wg.Done()
							environmentErr = environmentService.SyncEnvironment()
						}()

						wg.Wait()

						return errors.Join(
							serviceErr,
							environmentErr,
						)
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
											if err := serviceService.ForceResync(); err != nil {
												return fmt.Errorf("force resync services: %w", err)
											}

											if err := environmentService.ForceResync(); err != nil {
												return fmt.Errorf("force resync environments: %w", err)
											}

											return nil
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
		userGroupID string,
		onSave func(
			*tacvarsentity.Service,
			[]string,
			[]environmentDraft,
			[]tacvarsentity.Environment,
		),
	) {
		currentBusy, currentLoading := getOperationState()

		if currentBusy || currentLoading {
			return
		}

		go func() {
			groups, err := loadAccessGroups(false)
			if err != nil {
				fyne.Do(func() {
					dialog.ShowError(err, window)
				})
				return
			}

			var existingEnvironments []tacvarsentity.Environment

			if selectedService != nil {
				for _, environment := range environments {
					if environment.ServiceID == selectedService.ID {
						existingEnvironments = append(
							existingEnvironments,
							environment,
						)
					}
				}
			}

			fyne.Do(func() {
				showForm(
					window,
					selectedService,
					userGroupID,
					groups,
					loadAccessGroups,
					existingEnvironments,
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
					context.SelectedSot.AccessGroup.ID,
					func(
						updated *tacvarsentity.Service,
						groupIDs []string,
						drafts []environmentDraft,
						existing []tacvarsentity.Environment,
					) {
						updated.GroupIDs = groupIDs

						runOperation(
							"Saving Service changes...",
							func() error {
								var errs []error

								if err := serviceService.UpdateService(updated); err != nil {
									errs = append(errs, fmt.Errorf(
										"update service: %w",
										err,
									))
								}

								if err := syncEnvironments(
									environmentService,
									updated.ID,
									existing,
									drafts,
									masterKey,
								); err != nil {
									errs = append(errs, err)
								}

								return errors.Join(errs...)
							},
							func() {
								dialog.ShowInformation(
									"Success",
									"Service and environments successfully updated.",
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
							"Deleting Service and Environments...",
							func() error {
								latestEnvironments, _, err := environmentService.List()
								if err != nil {
									return fmt.Errorf("list environments: %w", err)
								}

								serviceEnvironments := make(
									[]tacvarsentity.Environment,
									0,
								)

								for _, environment := range latestEnvironments {
									if environment.ServiceID == selected.ID {
										serviceEnvironments = append(
											serviceEnvironments,
											environment,
										)
									}
								}

								if err := syncEnvironments(
									environmentService,
									selected.ID,
									serviceEnvironments,
									nil,
									masterKey,
								); err != nil {
									return fmt.Errorf(
										"delete service environments: %w",
										err,
									)
								}

								if err := environmentService.DeleteEnvironment(
									selected.ID,
									nil,
									true,
									masterKey,
								); err != nil {
									return fmt.Errorf(
										"delete local environment: %w",
										err,
									)
								}

								if err := serviceService.DeleteService(&selected); err != nil {
									return fmt.Errorf("delete service: %w", err)
								}

								return nil
							},
							func() {
								dialog.ShowInformation(
									"Success",
									"Service and all its environments successfully deleted.",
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

	entryList.OnSelected = func(id widget.ListItemID) {
		if id < 0 || id >= len(filteredServices) {
			return
		}

		currentBusy, currentLoading := getOperationState()
		if currentBusy || currentLoading {
			return
		}

		selectedService := filteredServices[id]

		serviceEnvironments := make([]environmentui.Environment, 0)

		// debug.LogJSON("services", filteredServices)
		// debug.LogJSON("environments", environments)

		for _, environment := range environments {
			if environment.ServiceID != selectedService.ID {
				continue
			}

			unwrappedKey, err := context.SelectedSot.AccessGroup.KeyPair.Open(environment.WrappedKey)
			if err != nil {
				dialog.ShowError(err, window)
				entryList.UnselectAll()
				return
			}

			serviceEnvironments = append(
				serviceEnvironments,
				environmentui.Environment{
					ID:           environment.ID,
					Name:         environment.Name,
					UnwrappedKey: unwrappedKey,
				},
			)
		}

		if len(serviceEnvironments) == 0 {
			dialog.ShowInformation(
				"No Environments",
				"This Service does not have any environments.",
				window,
			)
			entryList.UnselectAll()
			return
		}

		unwrappedServiceKey, err := context.SelectedSot.AccessGroup.KeyPair.Open(
			selectedService.WrappedKey,
		)

		if err != nil {
			dialog.ShowError(err, window)
			entryList.UnselectAll()
			return
		}

		variablesLoadingView := loading.New("Loading variables...")

		variablesScreen := environmentui.NewScreenWithEnvironments(
			window,
			appDeps,
			context,
			masterKey,
			environmentui.SelectedService{
				ID:           selectedService.ID,
				UnwrappedKey: unwrappedServiceKey,
			},
			serviceEnvironments,
			coreService.EnvironmentKey,
			coreService.EnvironmentValue,
			func() {
				content.Objects = []fyne.CanvasObject{
					serviceContent,
				}
				content.Refresh()

				entryList.UnselectAll()
			},
			variablesLoadingView,
		)

		content.Objects = []fyne.CanvasObject{
			variablesScreen.Content(),
		}
		content.Refresh()

		variablesScreen.Show()
	}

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
					context.SelectedSot.AccessGroup.ID,
					func(
						newService *tacvarsentity.Service,
						groupIDs []string,
						drafts []environmentDraft,
						_ []tacvarsentity.Environment,
					) {
						runOperation(
							"Creating Service...",
							func() error {
								serviceID, err := serviceService.CreateService(
									newService.Name,
									groupIDs,
								)
								if err != nil {
									return fmt.Errorf("create service: %w", err)
								}

								if err := environmentService.CreateEnvironment(
									serviceID,
									"",
									nil,
									true,
								); err != nil {
									return fmt.Errorf(
										"service created (%s), but failed to create local environment: %w",
										serviceID,
										err,
									)
								}

								if err := syncEnvironments(
									environmentService,
									serviceID,
									nil,
									drafts,
									masterKey,
								); err != nil {
									return fmt.Errorf(
										"service and local environment created (%s), but some environments failed: %w",
										serviceID,
										err,
									)
								}

								return nil
							},
							func() {
								dialog.ShowInformation(
									"Success",
									"Service and environments successfully created.",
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
		updatedEnvironments, _, environmentErr := environmentService.List()

		fyne.Do(func() {
			stateMu.Lock()
			listLoading = false
			stateMu.Unlock()

			if err != nil && updatedServices == nil {
				applyService(allServices, false)

				dialog.ShowError(err, window)

				// Tetap tampilkan halaman Service.
				content.Objects = []fyne.CanvasObject{
					serviceContent,
				}
				content.Refresh()

				updateActionStates()
				return
			}

			applyService(updatedServices, needSync)

			if environmentErr != nil {
				dialog.ShowError(environmentErr, window)
			} else {
				environments = append(
					[]tacvarsentity.Environment(nil),
					updatedEnvironments...,
				)
			}

			content.Objects = []fyne.CanvasObject{
				serviceContent,
			}
			content.Refresh()

			if err != nil {
				dialog.ShowError(err, window)
			}
		})
	}()

	return &Screen{
		Content: content,
	}
}

func syncEnvironments(
	environmentService *environmentservice.Service,
	serviceID string,
	existing []tacvarsentity.Environment,
	drafts []environmentDraft,
	masterKey string,
) error {
	var errs []error

	existingByID := make(map[string]tacvarsentity.Environment)
	processedIDs := make(map[string]bool)

	for _, environment := range existing {
		existingByID[environment.ID] = environment
	}

	for _, draft := range drafts {
		groupIDs := make([]string, 0)

		for groupID, selected := range draft.GroupIDs {
			if selected && groupID != "" {
				groupIDs = append(groupIDs, groupID)
			}
		}

		sort.Strings(groupIDs)

		if draft.ID == "" {
			if err := environmentService.CreateEnvironment(
				serviceID,
				draft.Name,
				groupIDs,
				false,
			); err != nil {
				errs = append(errs, fmt.Errorf(
					"create environment %q: %w",
					draft.Name,
					err,
				))
			}

			continue
		}

		original, exists := existingByID[draft.ID]
		if !exists {
			errs = append(errs, fmt.Errorf(
				"environment %q (%s): not found",
				draft.Name,
				draft.ID,
			))
			continue
		}

		processedIDs[draft.ID] = true

		originalGroupIDs := append(
			[]string(nil),
			original.GroupIDs...,
		)
		sort.Strings(originalGroupIDs)

		if original.Name == draft.Name &&
			equalStrings(originalGroupIDs, groupIDs) {
			continue
		}

		updated := original
		updated.Name = draft.Name
		updated.GroupIDs = groupIDs

		if err := environmentService.UpdateEnvironment(&updated, masterKey); err != nil {
			errs = append(errs, fmt.Errorf(
				"update environment %q: %w",
				draft.Name,
				err,
			))
		}
	}

	for _, original := range existing {
		if processedIDs[original.ID] {
			continue
		}

		if err := environmentService.DeleteEnvironment(serviceID, &original, false, masterKey); err != nil {
			errs = append(errs, fmt.Errorf(
				"delete environment %q: %w",
				original.Name,
				err,
			))
		}
	}

	return errors.Join(errs...)
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

// showForm tetap menggunakan implementasi Service Screen sebelumnya.
func showForm(
	window fyne.Window,
	selectedService *tacvarsentity.Service,
	userGroupID string,
	groups []tacenvaentity.AccessGroup,
	loadGroups func(bool) ([]tacenvaentity.AccessGroup, error),
	existingEnvironments []tacvarsentity.Environment,
	onSave func(
		*tacvarsentity.Service,
		[]string,
		[]environmentDraft,
		[]tacvarsentity.Environment,
	),
) {
	isEdit := selectedService != nil

	var currentService tacvarsentity.Service
	if isEdit {
		currentService = *selectedService
	}

	nameEntry := widget.NewEntry()
	nameEntry.SetText(currentService.Name)
	nameEntry.SetPlaceHolder("Enter service name")

	environmentDrafts := make([]environmentDraft, 0)

	if isEdit {
		// Pertahankan Environment yang sudah ada.
		for _, environment := range existingEnvironments {
			draft := environmentDraft{
				ID:       environment.ID,
				Name:     environment.Name,
				GroupIDs: make(map[string]bool),
			}

			for _, groupID := range environment.GroupIDs {
				draft.GroupIDs[groupID] = true
			}

			// User's current group must always have access.
			if userGroupID != "" {
				draft.GroupIDs[userGroupID] = true
			}

			environmentDrafts = append(environmentDrafts, draft)
		}
	} else {
		// Default environments for a new Service.
		for _, name := range []string{
			"Development",
			"Staging",
			"Production",
		} {
			groupIDs := make(map[string]bool)

			if userGroupID != "" {
				groupIDs[userGroupID] = true
			}

			environmentDrafts = append(environmentDrafts, environmentDraft{
				Name:     name,
				GroupIDs: groupIDs,
			})
		}
	}

	getEnvironmentGroupIDs := func() []string {
		groupIDs := make(map[string]bool)

		for _, environment := range environmentDrafts {
			for groupID, selected := range environment.GroupIDs {
				if selected && groupID != "" {
					groupIDs[groupID] = true
				}
			}
		}

		ids := make([]string, 0, len(groupIDs))

		for groupID := range groupIDs {
			ids = append(ids, groupID)
		}

		sort.Strings(ids)

		return ids
	}

	getEnvironmentGroupCount := func(environment environmentDraft) int {
		count := 0

		for groupID, selected := range environment.GroupIDs {
			if selected && groupID != "" {
				count++
			}
		}

		return count
	}

	getGroupName := func(groupID string) string {
		for _, group := range groups {
			if group.ID == groupID {
				return group.Name
			}
		}

		return ""
	}

	var updateEnvironmentList func()

	editEnvironment := func(index int) {
		if index < 0 || index >= len(environmentDrafts) {
			return
		}

		draft := environmentDraft{
			ID:       environmentDrafts[index].ID,
			Name:     environmentDrafts[index].Name,
			GroupIDs: make(map[string]bool),
		}

		for id, selected := range environmentDrafts[index].GroupIDs {
			draft.GroupIDs[id] = selected
		}

		if userGroupID != "" {
			draft.GroupIDs[userGroupID] = true
		}

		environmentNameEntry := widget.NewEntry()
		environmentNameEntry.SetText(draft.Name)
		environmentNameEntry.SetPlaceHolder("Enter environment name")

		groupList := container.NewVBox()

		updateGroupList := func(query string) {
			groupList.Objects = nil

			query = strings.ToLower(strings.TrimSpace(query))
			matched := 0

			for _, group := range groups {
				if !strings.Contains(
					strings.ToLower(group.Name),
					query,
				) {
					continue
				}

				matched++

				groupID := group.ID
				check := widget.NewCheck(
					group.Name,
					func(checked bool) {
						if groupID == userGroupID {
							draft.GroupIDs[groupID] = true
							return
						}

						if checked {
							draft.GroupIDs[groupID] = true
						} else {
							delete(draft.GroupIDs, groupID)
						}
					},
				)

				check.SetChecked(draft.GroupIDs[groupID])

				if groupID == userGroupID {
					check.Disable()
				}

				groupList.Add(check)
			}

			if matched == 0 {
				groupList.Add(widget.NewLabel("No access groups found."))
			}

			groupList.Refresh()
		}

		searchEntry := widget.NewEntry()
		searchEntry.SetPlaceHolder("Search groups...")
		searchEntry.OnChanged = func(query string) {
			updateGroupList(query)
		}

		selectAll := widget.NewButton(
			"Select All",
			func() {
				query := strings.ToLower(strings.TrimSpace(searchEntry.Text))

				for _, group := range groups {
					if strings.Contains(
						strings.ToLower(group.Name),
						query,
					) {
						draft.GroupIDs[group.ID] = true
					}
				}

				if userGroupID != "" {
					draft.GroupIDs[userGroupID] = true
				}

				updateGroupList(searchEntry.Text)
			},
		)

		clearSelection := widget.NewButton(
			"Deselect All",
			func() {
				query := strings.ToLower(strings.TrimSpace(searchEntry.Text))

				for _, group := range groups {
					if !strings.Contains(
						strings.ToLower(group.Name),
						query,
					) {
						continue
					}

					if group.ID != userGroupID {
						delete(draft.GroupIDs, group.ID)
					}
				}

				if userGroupID != "" {
					draft.GroupIDs[userGroupID] = true
				}

				updateGroupList(searchEntry.Text)
			},
		)

		var refreshButton *widget.Button
		refreshButton = widget.NewButtonWithIcon(
			"",
			theme.ViewRefreshIcon(),
			func() {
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

						if userGroupID != "" {
							draft.GroupIDs[userGroupID] = true
						}

						updateGroupList(searchEntry.Text)
					})
				}()
			},
		)

		groupToolbar := container.NewBorder(
			nil,
			nil,
			nil,
			container.NewHBox(
				selectAll,
				clearSelection,
				refreshButton,
			),
			searchEntry,
		)

		updateGroupList("")

		groupScroll := container.NewVScroll(groupList)
		groupScroll.SetMinSize(fyne.NewSize(420, 220))

		groupContent := container.NewBorder(
			groupToolbar,
			nil,
			nil,
			nil,
			groupScroll,
		)

		editorContent := container.NewVBox(
			widget.NewLabelWithStyle(
				"Environment Name",
				fyne.TextAlignLeading,
				fyne.TextStyle{Bold: true},
			),
			environmentNameEntry,
			widget.NewSeparator(),
			widget.NewLabelWithStyle(
				"Groups",
				fyne.TextAlignLeading,
				fyne.TextStyle{Bold: true},
			),
			groupContent,
		)

		editorContainer := container.NewGridWrap(
			fyne.NewSize(520, 440),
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

				if userGroupID != "" {
					draft.GroupIDs[userGroupID] = true
				}

				environmentDrafts[index].Name = strings.TrimSpace(
					environmentNameEntry.Text,
				)
				environmentDrafts[index].GroupIDs = draft.GroupIDs

				updateEnvironmentList()
			},
			window,
		)
	}

	environmentList := container.NewVBox()

	updateEnvironmentList = func() {
		environmentList.Objects = nil

		if len(environmentDrafts) == 0 {
			emptyState := container.NewVBox(
				widget.NewLabelWithStyle(
					"No environments yet",
					fyne.TextAlignCenter,
					fyne.TextStyle{Bold: true},
				),
				widget.NewLabelWithStyle(
					"Add an environment to organize your environment variables and secrets.",
					fyne.TextAlignCenter,
					fyne.TextStyle{},
				),
			)

			environmentList.Add(container.NewCenter(emptyState))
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

			groupIDs := make([]string, 0)

			for groupID, selected := range environment.GroupIDs {
				if selected && groupID != "" {
					groupIDs = append(groupIDs, groupID)
				}
			}

			sort.Strings(groupIDs)

			groupNames := make([]string, 0, len(groupIDs))

			for _, groupID := range groupIDs {
				name := getGroupName(groupID)
				if name == "" {
					name = groupID
				}

				groupNames = append(groupNames, name)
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
		"",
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
		widget.NewLabelWithStyle(
			"Environments",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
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

	updateEnvironmentList()

	nameSection := container.NewVBox(
		widget.NewLabelWithStyle(
			"Service Name",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
		nameEntry,
	)

	formContent := container.NewBorder(
		nameSection,
		nil,
		nil,
		nil,
		environmentContent,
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

			if len(environmentDrafts) == 0 {
				dialog.ShowInformation(
					"Invalid Service",
					"At least one environment is required.",
					window,
				)
				return
			}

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
			}

			currentService.Name = name

			groupIDs := getEnvironmentGroupIDs()

			if onSave != nil {
				onSave(
					&currentService,
					groupIDs,
					environmentDrafts,
					existingEnvironments,
				)
			}
		},
		window,
	)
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
