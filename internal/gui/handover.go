package gui

import (
	"sync/atomic"
	"time"

	"github.com/XYZ1024-alt/Sparrow/internal/gateway"
)

// Handover (socket transfer across live updates) has been removed in the slim
// build. These stubs keep callers in update/restart/app compiling cleanly.

var handoverHost atomic.Bool
var startExe string
var handedOver atomic.Bool
var onHandedOver func()
var handedOffWait = 16 * time.Minute

type handover struct{}

var pending atomic.Pointer[handover]

var handsOver = func() bool { return false }

func restartBusy() gateway.Busy { return gatewayBusy() }

func beginHandover(bundle, exe string, window bool, view string, quiet bool) bool { return false }

func leave(quit func()) { quit() }

func takeOver(exe string) int { return 0 }

func awaitExit(pid int, most time.Duration) {}

func clearOnceGone(pid int, bundle string) {}
