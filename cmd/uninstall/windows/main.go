package main

import (
	"kesi/launcher/internal/uninstall"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func init() {
	application.RegisterEvent[uninstall.UninstallProgress]("uninstall:progress")
}

func main() {
	app := application.New(application.Options{
		Name:        "KESI Uninstaller",
		Description: "KESI 系统卸载程序",
		Services: []application.Service{
			application.NewService(&uninstall.UninstallService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(uninstall.Frontend),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "KESI 系统卸载",
		Width:            600,
		Height:           800,
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
