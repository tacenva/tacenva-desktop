package sourceoftruth

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tacenva/database"
	"github.com/tacenva/tacenva-core/config"
	tacenvaentity "github.com/tacenva/tacenva-core/entity"
	"github.com/tacenva/tacenva-core/util/keyring"
	"github.com/tacenva/tacenva-desktop/internal/ui/app"
	"github.com/tacenva/tacenva-desktop/internal/ui/configfile"
	"github.com/tacenva/tacenva-desktop/internal/ui/discovery"
	"github.com/tacenva/tacenva-desktop/internal/ui/setting"
	"github.com/tacenva/tacenva-services/api"
	tacenvaserviceapp "github.com/tacenva/tacenva-services/app"
	"github.com/tacenva/tacenva-services/app/sourceoftruth"
	"github.com/tacenva/tacenva-services/entity"
	tacpassapp "github.com/tacenva/tacpass-core/app"
	tacvarsapp "github.com/tacenva/tacvars-core/app"
)

type OpenNodeFunc func(
	selectedSot *entity.SourceOfTruth,
	masterKey string,
	onBack func(),
) fyne.CanvasObject

type Screen struct {
	Content    fyne.CanvasObject
	sotService *sourceoftruth.Service

	list      *widget.List
	search    *widget.Entry
	newButton *widget.Button

	discoveryState   *discovery.State
	discoveryStatus  *widget.Label
	discoveryLoading *widget.ProgressBarInfinite
}

func New(
	window fyne.Window,
	appDeps *tacenvaserviceapp.Deps,
	version string,
	masterKey string,
	tacpassService *tacpassapp.Services,
	tacvarsService *tacvarsapp.Services,
	sotService *sourceoftruth.Service,
	discoveryState *discovery.State,
) *Screen {
	allSot, err := sotService.List()
	if err != nil {
		allSot = nil
	}

	filteredSot := append([]entity.SourceOfTruth(nil), allSot...)

	filterSot := func(
		items []entity.SourceOfTruth,
		query string,
	) []entity.SourceOfTruth {
		query = strings.ToLower(strings.TrimSpace(query))

		if query == "" {
			return append([]entity.SourceOfTruth(nil), items...)
		}

		filtered := make([]entity.SourceOfTruth, 0, len(items))

		for _, item := range items {
			identity := strings.ToLower(item.SotIdentity)
			address := strings.ToLower(item.Address)

			if strings.Contains(identity, query) ||
				strings.Contains(address, query) {
				filtered = append(filtered, item)
			}
		}

		return filtered
	}

	title := widget.NewLabelWithStyle(
		"Source of Truth",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	subtitle := widget.NewLabel("Choose node")

	headerContent := container.NewVBox(
		title,
		subtitle,
	)

	header := container.New(
		layout.NewCustomPaddedLayout(
			0,
			0,
			24,
			24,
		),
		headerContent,
	)

	var list *widget.List
	var searchTimer *time.Timer
	var updateDiscoveryUI func()

	search := widget.NewEntry()
	search.SetPlaceHolder("Search by identity or address...")

	showDiscoveryWait := func() {
		dialog.ShowInformation(
			"Discovery in Progress",
			"Please wait until discovery is complete.",
			window,
		)
	}

	reload := func() {
		updatedList, err := sotService.List()
		if err != nil {
			dialog.ShowError(err, window)
			return
		}

		allSot = updatedList
		filteredSot = filterSot(allSot, search.Text)

		list.UnselectAll()
		list.Refresh()
	}

	openNode := func(
		selectedSot *entity.SourceOfTruth,
		masterKey string,
		onBack func(),
	) (fyne.CanvasObject, error) {
		nodeContext := &tacenvaserviceapp.Context{
			SelectedSot: selectedSot,
			NodeDB: database.New(
				appDeps.Config.Path(
					config.NodeDirName,
					selectedSot.ID,
					"vault",
				),
			),
			IsRemote: selectedSot.Address != "localhost",
		}

		if nodeContext.IsRemote {
			appDeps.Client.SetToken(
				nodeContext.SelectedSot.Auth.Token,
			)

			fingerprint := ""

			if nodeContext.SelectedSot.TLSFingerprint != nil {
				fingerprint = *nodeContext.SelectedSot.TLSFingerprint
			}

			appDeps.Client.ConfigureTLS(
				nodeContext.SelectedSot.Address,
				api.TLSConfig{
					Fingerprint: fingerprint,

					OnFirstTrust: func(fingerprint string) error {
						nodeContext.SelectedSot.TLSFingerprint = &fingerprint

						return sotService.Update(
							nodeContext.SelectedSot,
						)
					},
				},
			)

			if nodeContext.SelectedSot.Auth.Status != tacenvaentity.UserStatusApproved {
				if err := sotService.CheckStatus(selectedSot); err != nil {
					return nil, err
				}

				if selectedSot.Auth.Status != tacenvaentity.UserStatusApproved {
					return nil, errors.New("Status is not approved yet")
				}
			}

			nodeContext.AuthorizedUser = nil
		} else {
			authorizedUser, err := tacpassService.Auth.GetUserData(
				nodeContext.SelectedSot.Auth.Token,
			)
			if err != nil {
				return nil, err
			}

			nodeContext.AuthorizedUser = authorizedUser
		}

		vaultDir := appDeps.Config.Path(
			config.NodeDirName,
			selectedSot.ID,
			"vault",
		)

		serviceDir := appDeps.Config.Path(
			config.NodeDirName,
			selectedSot.ID,
			"service",
		)

		if nodeContext.IsRemote {
			if err := tacpassService.Vault.Replica.SetConfig(
				vaultDir,
				masterKey,
			); err != nil {
				return nil, err
			}

			if err := tacvarsService.Service.Replica.SetConfig(
				serviceDir,
				masterKey,
			); err != nil {
				return nil, err
			}
		} else {
			tacpassService.Vault.Sot.SetConfig(vaultDir)
			tacvarsService.Service.Sot.SetConfig(serviceDir)
		}

		var nodeScreen *app.Screen

		nodeScreen = app.New(
			window,
			appDeps,
			nodeContext,
			masterKey,
			tacpassService,
			tacvarsService,
			sotService,
			func() {
				nodeScreen.Stop()
				onBack()
			},
		)

		return nodeScreen.Content, nil
	}

	list = widget.NewList(
		func() int {
			return len(filteredSot)
		},
		func() fyne.CanvasObject {
			identity := widget.NewLabel("")
			address := widget.NewLabel("")

			identity.Wrapping = fyne.TextWrapBreak
			address.Wrapping = fyne.TextWrapBreak
			identity.TextStyle = fyne.TextStyle{Bold: true}

			editButton := widget.NewButtonWithIcon(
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
					editButton,
					deleteButton,
				),
			)

			identityCell := container.NewBorder(
				nil, nil, nil, nil,
				identity,
			)

			addressCell := container.NewBorder(
				nil, nil, nil, nil,
				address,
			)

			actionCell := container.NewBorder(
				nil, nil, nil, actions,
				nil,
			)

			return container.NewGridWithColumns(
				3,
				identityCell,
				addressCell,
				actionCell,
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(filteredSot) {
				return
			}

			selectedSot := filteredSot[id]

			row, ok := obj.(*fyne.Container)
			if !ok || len(row.Objects) < 3 {
				return
			}

			identityCell, ok := row.Objects[0].(*fyne.Container)
			if !ok || len(identityCell.Objects) == 0 {
				return
			}

			addressCell, ok := row.Objects[1].(*fyne.Container)
			if !ok || len(addressCell.Objects) == 0 {
				return
			}

			actionCell, ok := row.Objects[2].(*fyne.Container)
			if !ok || len(actionCell.Objects) == 0 {
				return
			}

			identity, ok := identityCell.Objects[0].(*widget.Label)
			if !ok {
				return
			}

			address, ok := addressCell.Objects[0].(*widget.Label)
			if !ok {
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

			editButton, ok := actions.Objects[0].(*widget.Button)
			if !ok {
				return
			}

			deleteButton, ok := actions.Objects[1].(*widget.Button)
			if !ok {
				return
			}

			identity.SetText(selectedSot.SotIdentity)
			address.SetText(selectedSot.Address)

			if discoveryState.Done() {
				editButton.Enable()
				deleteButton.Enable()
			} else {
				editButton.Disable()
				deleteButton.Disable()
			}

			editButton.OnTapped = func() {
				if !discoveryState.Done() {
					showDiscoveryWait()
					return
				}

				selected := selectedSot

				showForm(
					window,
					&selected,
					func(updatedSot *entity.SourceOfTruth, _ keyring.KeyPair) error {
						if err := sotService.Update(updatedSot); err != nil {
							return err
						}

						fyne.Do(reload)
						return nil
					},
					appDeps.Config.Server,
				)
			}

			deleteButton.OnTapped = func() {
				if !discoveryState.Done() {
					showDiscoveryWait()
					return
				}

				selected := selectedSot

				showDeleteConfirm(
					window,
					selected.SotIdentity,
					func() {
						if err := sotService.Delete(&selected); err != nil {
							dialog.ShowError(err, window)
							return
						}

						reload()
					},
				)
			}

			obj.Refresh()
			list.SetItemHeight(id, obj.MinSize().Height)
		},
	)

	search.OnChanged = func(query string) {
		if searchTimer != nil {
			searchTimer.Stop()
		}

		searchTimer = time.AfterFunc(200*time.Millisecond, func() {
			filtered := filterSot(allSot, query)

			fyne.Do(func() {
				filteredSot = filtered
				list.UnselectAll()
				list.Refresh()
			})
		})
	}

	newButton := widget.NewButtonWithIcon(
		"New",
		theme.ContentAddIcon(),
		func() {
			if !discoveryState.Done() {
				showDiscoveryWait()
				return
			}

			showForm(
				window,
				nil,
				func(newSot *entity.SourceOfTruth, keyPair keyring.KeyPair) error {
					_, err := sotService.Create(
						newSot.SotIdentity,
						newSot.Address,
						keyPair,
						newSot.SyncMode,
					)
					if err != nil {
						return err
					}

					fyne.Do(reload)
					return nil
				},
				appDeps.Config.Server,
			)
		},
	)

	if !discoveryState.Done() {
		newButton.Disable()
	}

	newButtonContainer := container.NewGridWrap(
		fyne.NewSize(90, 36),
		newButton,
	)

	searchToolbar := container.New(
		layout.NewCustomPaddedLayout(
			0,
			0,
			24,
			24,
		),
		container.NewBorder(
			nil,
			nil,
			nil,
			newButtonContainer,
			search,
		),
	)

	listContent := container.NewBorder(
		searchToolbar,
		nil,
		nil,
		nil,
		container.New(
			layout.NewCustomPaddedLayout(
				0,
				0,
				24,
				24,
			),
			list,
		),
	)

	helpButton := widget.NewButtonWithIcon(
		"Help",
		theme.HelpIcon(),
		func() {
			link, err := url.Parse(
				"https://tacenva.github.io/tacenva-desktop/getting-started/",
			)
			if err != nil {
				dialog.ShowError(err, window)
				return
			}

			if err := fyne.CurrentApp().OpenURL(link); err != nil {
				dialog.ShowError(err, window)
			}
		},
	)

	helpButtonContainer := container.NewGridWrap(
		fyne.NewSize(90, 36),
		helpButton,
	)

	settingsButton := widget.NewButtonWithIcon(
		"Settings",
		theme.SettingsIcon(),
		func() {
			previousContent := window.Content()

			settingScreen := setting.New(
				window,
				version,
				sotService.ChangePassword,

				func() (string, int, error) {
					cfg, err := sotService.GetServerConfig()
					if err != nil {
						return "", 0, err
					}

					return cfg.Hostname, cfg.Port, nil
				},

				sotService.UpdateServerConfig,
			)

			backButton := widget.NewButtonWithIcon(
				"Back",
				theme.NavigateBackIcon(),
				func() {
					window.SetContent(previousContent)
				},
			)

			settingsHeader := container.New(
				layout.NewCustomPaddedLayout(
					0,
					0,
					24,
					24,
				),
				container.NewHBox(
					backButton,
					widget.NewLabelWithStyle(
						"Settings",
						fyne.TextAlignLeading,
						fyne.TextStyle{Bold: true},
					),
				),
			)

			settingsContent := container.NewBorder(
				settingsHeader,
				nil,
				nil,
				nil,
				settingScreen.Content,
			)

			window.SetContent(settingsContent)
		},
	)

	settingsButtonContainer := container.NewGridWrap(
		fyne.NewSize(90, 36),
		settingsButton,
	)

	actionsContent := container.NewHBox(
		helpButtonContainer,
		settingsButtonContainer,
		layout.NewSpacer(),
	)

	actions := container.New(
		layout.NewCustomPaddedLayout(
			0,
			0,
			24,
			24,
		),
		actionsContent,
	)

	discoveryStatus := widget.NewLabel(
		"Discovering Source of Truth...",
	)

	discoveryLoading := widget.NewProgressBarInfinite()

	rediscoverButton := widget.NewButtonWithIcon(
		"",
		theme.SearchReplaceIcon(),
		nil,
	)

	rediscoverButton.Disable()

	discoveryIndicator := container.NewHBox(
		discoveryLoading,
		discoveryStatus,
		rediscoverButton,
	)

	discoveryBar := container.New(
		layout.NewCustomPaddedLayout(
			8,
			8,
			12,
			12,
		),
		discoveryIndicator,
	)

	discoveryBarRight := container.NewHBox(
		layout.NewSpacer(),
		discoveryBar,
	)

	footer := container.NewBorder(
		nil,
		nil,
		nil,
		nil,
		actions,
	)

	footerRight := container.NewBorder(
		nil,
		nil,
		nil,
		discoveryBarRight,
		footer,
	)

	content := container.NewBorder(
		header,
		footerRight,
		nil,
		nil,
		listContent,
	)

	screen := &Screen{
		Content:          content,
		sotService:       sotService,
		list:             list,
		search:           search,
		newButton:        newButton,
		discoveryState:   discoveryState,
		discoveryStatus:  discoveryStatus,
		discoveryLoading: discoveryLoading,
	}

	updateDiscoveryUI = func() {
		discoveryLoading.Hide()

		if discoveryState.Error() != nil {
			discoveryStatus.SetText("Discovery failed")
		} else {
			discoveryStatus.SetText(
				fmt.Sprintf(
					"Discovery complete · %d server(s) found",
					discoveryState.Count(),
				),
			)
		}

		newButton.Enable()
		rediscoverButton.Enable()

		list.Refresh()
		content.Refresh()
	}

	rediscoverButton.OnTapped = func() {
		if !discoveryState.Rediscover() {
			return
		}

		discoveryLoading.Show()
		discoveryStatus.SetText("Discovering Source of Truth...")

		newButton.Disable()
		rediscoverButton.Disable()

		list.Refresh()
		content.Refresh()

		discoveryState.OnDone(func() {
			fyne.Do(updateDiscoveryUI)
		})
	}

	if discoveryState.Done() {
		updateDiscoveryUI()
	} else {
		discoveryState.OnDone(func() {
			fyne.Do(updateDiscoveryUI)
		})
	}

	list.OnSelected = func(id widget.ListItemID) {
		if !discoveryState.Done() {
			list.Unselect(id)
			showDiscoveryWait()
			return
		}

		if id < 0 || id >= len(filteredSot) {
			return
		}

		selectedSot := filteredSot[id]

		loading := widget.NewProgressBarInfinite()
		status := widget.NewLabel("Opening Source of Truth...")

		loadingContainer := container.NewVBox(
			layout.NewSpacer(),
			container.NewCenter(
				container.NewVBox(
					container.NewCenter(loading),
					container.NewCenter(status),
				),
			),
			layout.NewSpacer(),
		)

		previousContent := window.Content()

		list.Unselect(id)
		window.SetContent(loadingContainer)

		go func() {
			nodeContent, err := openNode(
				&selectedSot,
				masterKey,
				func() {
					fyne.Do(func() {
						window.SetContent(content)

						appDeps.Client.ClearToken()
						appDeps.Client.ClearTLS(selectedSot.Address)

						reload()
					})
				},
			)

			fyne.Do(func() {
				if window.Content() != loadingContainer {
					loading.Stop()
					return
				}

				loading.Stop()

				if err != nil {
					appDeps.Client.ClearToken()
					appDeps.Client.ClearTLS(selectedSot.Address)

					window.SetContent(previousContent)
					dialog.ShowError(err, window)
					return
				}

				window.SetContent(nodeContent)
			})
		}()
	}

	return screen
}

func showForm(
	window fyne.Window,
	selectedSot *entity.SourceOfTruth,
	onSave func(sot *entity.SourceOfTruth, keyPair keyring.KeyPair) error,
	server config.ServerConfig,
) {
	isEdit := selectedSot != nil

	var sot entity.SourceOfTruth

	if isEdit {
		sot = *selectedSot
	}

	identityEntry := widget.NewEntry()
	identityEntry.SetText(sot.SotIdentity)
	identityEntry.SetPlaceHolder("Optional alias")

	addressEntry := widget.NewEntry()
	addressEntry.SetText(sot.Address)
	addressEntry.SetPlaceHolder("Source of Truth address")

	secretKeyEntry := widget.NewMultiLineEntry()
	secretKeyEntry.SetPlaceHolder("Paste secret key")
	secretKeyEntry.SetMinRowsVisible(4)
	secretKeyEntry.Wrapping = fyne.TextWrapBreak

	if sot.Auth != nil &&
		(sot.Auth.KeyPairOfAccessUnit.PublicKey != "" ||
			sot.Auth.KeyPairOfAccessUnit.PrivateKey != "") {
		secret, err := sot.Auth.KeyPairOfAccessUnit.EncodedKey()
		if err != nil {
			dialog.ShowError(err, window)
			return
		}

		secretKeyEntry.SetText(secret)
	}

	syncModeSelect := widget.NewSelect(
		[]string{
			string(entity.SyncModeManual),
			string(entity.SyncModeAuto),
		},
		nil,
	)

	if sot.SyncMode != "" {
		syncModeSelect.SetSelected(string(sot.SyncMode))
	} else {
		syncModeSelect.SetSelected(string(entity.SyncModeManual))
	}

	formItems := []*widget.FormItem{
		widget.NewFormItem("Identity", identityEntry),
		widget.NewFormItem("Address", addressEntry),
		widget.NewFormItem("Secret Key", secretKeyEntry),
	}

	if addressEntry.Text != "localhost" {
		formItems = append(
			formItems,
			widget.NewFormItem("Sync Mode", syncModeSelect),
		)
	}

	form := widget.NewForm(formItems...)

	formContainer := container.NewGridWrap(
		fyne.NewSize(650, 420),
		form,
	)

	title := "New Source of Truth"

	if isEdit {
		title = "Edit Source of Truth"
	}

	var formDialog dialog.Dialog

	loading := widget.NewProgressBarInfinite()
	loading.Hide()

	loadingLabel := widget.NewLabel("Saving Source of Truth...")
	loadingLabel.Hide()

	loadingContainer := container.NewVBox(
		loading,
		container.NewCenter(loadingLabel),
	)

	loadButton := widget.NewButtonWithIcon(
		"Load from File",
		theme.FolderOpenIcon(),
		func() {
			configfile.ShowLoadSourceOfTruth(
				window,
				func(fileData configfile.SourceOfTruthFile) {
					addressEntry.SetText(fileData.Address)
					secretKeyEntry.SetText(fileData.SecretKey)
				},
			)
		},
	)

	saveToFileButton := widget.NewButtonWithIcon(
		"Save to File",
		theme.DownloadIcon(),
		func() {
			address := strings.TrimSpace(addressEntry.Text)
			secretKey := strings.TrimSpace(secretKeyEntry.Text)

			if address == "" {
				dialog.ShowInformation(
					"Invalid Input",
					"Address is required.",
					window,
				)
				return
			}

			if _, err := keyring.FromEncodedKey(secretKey); err != nil {
				dialog.ShowError(err, window)
				return
			}

			configfile.ShowSaveSourceOfTruth(
				window,
				configfile.SourceOfTruthFile{
					Address:   address,
					SecretKey: secretKey,
				},
				identityEntry.Text,
				server,
			)
		},
	)

	fileActions := container.NewHBox(
		layout.NewSpacer(),
	)

	if isEdit {
		fileActions.Add(saveToFileButton)
	}

	fileActions.Add(loadButton)

	cancelButton := widget.NewButton("Cancel", func() {
		formDialog.Hide()
	})

	saveButton := widget.NewButton("Save", nil)

	saveButton.OnTapped = func() {
		address := strings.TrimSpace(addressEntry.Text)
		secretKey := strings.TrimSpace(secretKeyEntry.Text)

		if address == "" {
			dialog.ShowInformation(
				"Invalid Input",
				"Address is required.",
				window,
			)
			return
		}

		keyPair, err := keyring.FromEncodedKey(secretKey)
		if err != nil {
			dialog.ShowError(err, window)
			return
		}

		if isEdit {
			if sot.Auth == nil {
				dialog.ShowError(
					errors.New("Source of Truth authentication data is unavailable"),
					window,
				)
				return
			}

			sot.Auth.KeyPairOfAccessUnit = *keyPair
		}

		sot.SotIdentity = strings.TrimSpace(identityEntry.Text)
		sot.Address = address
		sot.SyncMode = entity.SyncMode(syncModeSelect.Selected)

		if onSave == nil {
			formDialog.Hide()
			return
		}

		saveButton.Disable()
		cancelButton.Disable()
		loadButton.Disable()
		saveToFileButton.Disable()

		identityEntry.Disable()
		addressEntry.Disable()
		secretKeyEntry.Disable()
		syncModeSelect.Disable()

		loading.Show()
		loadingLabel.Show()
		loading.Start()

		sotToSave := sot
		keyPairToSave := *keyPair

		go func() {
			err := onSave(&sotToSave, keyPairToSave)

			fyne.Do(func() {
				loading.Stop()
				loading.Hide()
				loadingLabel.Hide()

				if err != nil {
					saveButton.Enable()
					cancelButton.Enable()
					loadButton.Enable()

					if isEdit {
						saveToFileButton.Enable()
					}

					identityEntry.Enable()
					addressEntry.Enable()
					secretKeyEntry.Enable()
					syncModeSelect.Enable()

					dialog.ShowError(err, window)
					return
				}

				formDialog.Hide()

				message := "Source of Truth created successfully."
				if isEdit {
					message = "Source of Truth updated successfully."
				}

				dialog.ShowInformation(
					"Success",
					message,
					window,
				)
			})
		}()
	}

	formActions := container.NewHBox(
		layout.NewSpacer(),
		cancelButton,
		saveButton,
		layout.NewSpacer(),
	)

	formContent := container.NewVBox(
		fileActions,
		formContainer,
		loadingContainer,
		formActions,
	)

	formDialog = dialog.NewCustomWithoutButtons(
		title,
		formContent,
		window,
	)

	formDialog.Resize(fyne.NewSize(700, 520))
	formDialog.Show()
}

func showDeleteConfirm(
	window fyne.Window,
	identity string,
	onDelete func(),
) {
	dialog.ShowConfirm(
		"Delete Source of Truth",
		"Source of Truth \""+identity+"\" will be deleted. Do you want to continue?",
		func(ok bool) {
			if !ok {
				return
			}

			onDelete()
		},
		window,
	)
}
