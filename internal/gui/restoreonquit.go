package gui

// Agent config disconnect/restore on quit is removed in the slim build.
func restoreOnQuit() bool       { return false }
func finishAgentRoutesOnQuit()  {}
func restoreAgentsOnQuit()      {}
func quitDisconnect() error     { return nil }
func rewireAgentsOnStart()      {}
