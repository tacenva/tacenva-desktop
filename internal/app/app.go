package app

import (
	"log"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tacenva/tacenva-desktop/internal/ui/login"

	replicaCore "github.com/tacenva/tacenva-services/app"
	"github.com/tacenva/tacenva-services/app/sourceoftruth"

	tacenvaapp "github.com/tacenva/tacenva-core/app"
	tacpassapp "github.com/tacenva/tacpass-core/app"
	tacvarsapp "github.com/tacenva/tacvars-core/app"
)

func Run(dev bool) {
	a := app.NewWithID("com.tacenva.password")

	window := a.NewWindow("Tacenva Password")
	window.Resize(fyne.NewSize(1000, 650))

	activity := widget.NewActivity()
	activity.Start()

	statusLabel := widget.NewLabel("Preparing Tacenva...")
	statusLabel.Alignment = fyne.TextAlignCenter

	loadingContent := container.NewVBox(
		container.NewCenter(
			widget.NewIcon(theme.ComputerIcon()),
		),
		container.NewCenter(activity),
		container.NewCenter(statusLabel),
	)

	window.SetContent(
		container.NewCenter(
			container.NewPadded(loadingContent),
		),
	)

	window.Show()

	go func() {
		appDeps, err := replicaCore.Setup(dev)
		if err != nil {
			showStartupError(
				window,
				activity,
				statusLabel,
				err,
			)
			return
		}

		fyne.Do(func() {
			statusLabel.SetText("Initializing services...")
		})

		tacenvaService, err := tacenvaapp.NewServices(
			appDeps.CoreDB,
			appDeps.BackupDB,
			appDeps.Config,
		)
		if err != nil {
			showStartupError(
				window,
				activity,
				statusLabel,
				err,
			)
			return
		}

		tacpassservices := tacpassapp.NewServices(
			appDeps.CoreDB,
			tacenvaService,
		)
		tacvarsservices := tacvarsapp.NewServices(
			appDeps.CoreDB,
			tacenvaService,
		)
		sotService := sourceoftruth.NewService(
			appDeps,
			tacenvaService.Auth,
			tacenvaService.AccessControl,
		)

		loginScreen := login.New(
			window,
			appDeps,
			Version,
			tacpassservices,
			tacvarsservices,
			sotService,
		)

		fyne.Do(func() {
			activity.Stop()
			window.SetContent(loginScreen.Content)
			window.Show()
		})
	}()

	window.ShowAndRun()
}

func showStartupError(
	window fyne.Window,
	activity *widget.Activity,
	statusLabel *widget.Label,
	err error,
) {
	log.Printf("[STARTUP] %v", err)

	fyne.Do(func() {
		activity.Stop()

		statusLabel.SetText(
			"Failed to start Tacenva: " + err.Error(),
		)
	})
}
