package main

import (
	"errors"
	"flag"
	"log"
	"log/slog"
	"net/http"

	"nocode_go/internal/desktoppet"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	petWindowWidth  = 450
	petWindowHeight = 310
)

func main() {
	serverURL := flag.String("server", "http://127.0.0.1:8765", "nocode 主程序地址")
	flag.Parse()

	lock, err := acquirePetInstanceLock(*serverURL)
	if err != nil {
		if errors.Is(err, errPetInstanceAlreadyRunning) {
			log.Printf("同一个 nocode 后端的桌宠已经运行：%s", *serverURL)
			return
		}
		log.Fatal(err)
	}
	defer lock.Release()

	petApp := NewPetApp(*serverURL)
	registerPetBindingMethodIDs()
	app := application.New(application.Options{
		Name:        "NoCode Desktop Pet",
		Description: "董事长助理桌面宠物",
		LogLevel:    slog.LevelWarn,
		Assets: application.AssetOptions{
			Handler:        petAssetHandler(*serverURL),
			DisableLogging: true,
		},
		Services: []application.Service{
			application.NewService(petApp),
		},
		Mac: petMacOptions(),
	})

	position := initialWindowState(app)
	window := app.Window.NewWithOptions(petWindowOptions(position.WindowX, position.WindowY, *serverURL))
	petApp.BindWindow(window)
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		screen := app.Screen.GetPrimary()
		if screen == nil {
			return
		}
		petApp.placeWindowAtStartup(screenWorkAreaBounds(screen))
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// petMacOptions 让桌宠作为主程序的辅助窗口运行，不在 Dock 中显示独立应用图标。
func petMacOptions() application.MacOptions {
	return application.MacOptions{
		ActivationPolicy: application.ActivationPolicyAccessory,
		ApplicationShouldTerminateAfterLastWindowClosed: true,
	}
}

func petWindowOptions(x int, y int, serverURL string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name:                       "desktop-pet",
		Title:                      "董事长助理",
		URL:                        "/",
		Width:                      petWindowWidth,
		Height:                     petWindowHeight,
		MinWidth:                   petWindowWidth,
		MinHeight:                  petWindowHeight,
		MaxWidth:                   petWindowWidth,
		MaxHeight:                  petWindowHeight,
		X:                          x,
		Y:                          y,
		InitialPosition:            application.WindowXY,
		AlwaysOnTop:                true,
		DisableResize:              true,
		Frameless:                  true,
		IgnoreMouseEvents:          true,
		BackgroundType:             application.BackgroundTypeTransparent,
		BackgroundColour:           application.NewRGBA(0, 0, 0, 0),
		DevToolsEnabled:            false,
		DefaultContextMenuDisabled: true,
		MinimiseButtonState:        application.ButtonHidden,
		MaximiseButtonState:        application.ButtonHidden,
		FullscreenButtonState:      application.ButtonHidden,
		Mac: application.MacWindow{
			Backdrop:      application.MacBackdropTransparent,
			DisableShadow: true,
			TitleBar:      application.MacTitleBarHidden,
			WindowLevel:   application.MacWindowLevelFloating,
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
				application.MacWindowCollectionBehaviorFullScreenAuxiliary |
				application.MacWindowCollectionBehaviorIgnoresCycle,
		},
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true,
		},
	}
}

func petAssetHandler(serverURL string) http.Handler {
	html := []byte(petHTML(serverURL))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/index.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(html)
		case "/favicon.ico":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
}

func initialWindowState(app *application.App) desktoppet.WindowState {
	size := desktoppet.WindowSize{Width: petWindowWidth, Height: petWindowHeight}
	screen := app.Screen.GetPrimary()
	if screen == nil {
		return desktoppet.DefaultWindowState(desktoppet.ScreenBounds{Width: 1440, Height: 900}, size)
	}
	return desktoppet.DefaultWindowState(screenWorkAreaBounds(screen), size)
}

func screenWorkAreaBounds(screen *application.Screen) desktoppet.ScreenBounds {
	return desktoppet.ScreenBounds{
		X:      screen.WorkArea.X,
		Y:      screen.WorkArea.Y,
		Width:  screen.WorkArea.Width,
		Height: screen.WorkArea.Height,
	}
}
