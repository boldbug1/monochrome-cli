package tui

// keyHelp describes a keybinding shown in the help modal.
type keyHelp struct {
	key  string
	desc string
}

var helpSections = []struct {
	title string
	items []keyHelp
}{
	{
		title: "Navigation",
		items: []keyHelp{
			{"1–6 / Tab", "Switch view"},
			{"j / k  ↑ / ↓", "Move cursor"},
			{"Enter", "Play / Open / Select"},
			{"Esc", "Back / Close modal"},
			{"/", "Focus search input"},
			{"?", "Toggle this help"},
			{"Q / Ctrl+C", "Quit cleanly"},
		},
	},
	{
		title: "Playback & Visualizer",
		items: []keyHelp{
			{"Space", "Play / Pause"},
			{"n / p", "Next / Previous track"},
			{"h / l  ← / →", "Seek -5s / +5s"},
			{"- / +", "Volume -5% / +5%"},
			{"m", "Mute / Unmute"},
			{"s / r", "Toggle Shuffle / Cycle Repeat"},
			{"v", "Cycle Visualizer (bars/mirror/scope)"},
		},
	},
	{
		title: "Library & Downloads",
		items: []keyHelp{
			{"a", "Add track to playlist"},
			{"e", "Enqueue track (append to queue)"},
			{"E", "Play next in queue"},
			{"d", "Download track (FLAC/M4A)"},
			{"c / R / x", "Create / Rename / Delete (in Playlists/Settings)"},
			{"u / d", "Reorder item up / down (Queue/Playlist)"},
			{"p", "Ping all instances (in Settings)"},
		},
	},
}
