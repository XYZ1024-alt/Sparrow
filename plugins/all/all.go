// Package all registers every built-in plugin. Only magpie's main imports
// it: core never imports a plugin, and a plugin never imports another.
package all

import (
	_ "github.com/XYZ1024-alt/Sparrow/plugins/gateway"
	_ "github.com/XYZ1024-alt/Sparrow/plugins/groups"
	_ "github.com/XYZ1024-alt/Sparrow/plugins/middleware"
	_ "github.com/XYZ1024-alt/Sparrow/plugins/rotation"
	_ "github.com/XYZ1024-alt/Sparrow/plugins/routing"
	_ "github.com/XYZ1024-alt/Sparrow/plugins/tools"
	_ "github.com/XYZ1024-alt/Sparrow/plugins/usage"
	_ "github.com/XYZ1024-alt/Sparrow/plugins/warmups"
)
