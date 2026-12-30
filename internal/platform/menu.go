package platform

// Action represents a semantic UI/menu command dispatched by OS menus (macOS NSMenu)
// or in-app menus/shortcuts.
type Action int

const (
	ActionNone Action = iota
	ActionOpenFiles
	ActionOpenFolder
	ActionOpenConfig
	ActionCloseTab
	ActionReload
	ActionModeStyled
	ActionModeRaw
	ActionModeSplit
	ActionToggleFiles
	ActionToggleOutline
	ActionCycleChrome
	ActionFind
	ActionPalette
	ActionZoomIn
	ActionZoomOut
	ActionZoomReset
	ActionSetTheme
	ActionQuit
	ActionSave
	ActionSaveAs
	ActionInstallCLI
	ActionNewWindow
	ActionOpenURL
	ActionCheckUpdates
)

// MenuEvent carries a dispatched platform menu action and optional string argument
// (such as a theme name for ActionSetTheme).
type MenuEvent struct {
	Action Action
	Arg    string
}

// MenuHandler receives native OS menu selections (e.g. from macOS Cocoa NSMenu).
type MenuHandler func(MenuEvent)
