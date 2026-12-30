package cli

import (
	"errors"
	"os"

	"github.com/XYZ1024-alt/Sparrow/internal/access"
	"github.com/XYZ1024-alt/Sparrow/internal/gateway"
	"github.com/XYZ1024-alt/Sparrow/internal/settings"
	fmt "github.com/XYZ1024-alt/Sparrow/internal/termsafe/termfmt"
)

const lanUsage = `usage: sparrow lan [on|off|tunnels [on|off]|localkey [on|off]]
  Settings › Network and sharing › Share on local network, from a terminal (rael_tao
  on X: a server's gateway listened on [::] after sharing was turned off).
    sparrow lan          whether the gateway is shared, and where it listens
    sparrow lan on       other computers on this network reach it, with a gateway key
    sparrow lan off      only this computer reaches it: it listens on 127.0.0.1
    sparrow lan tunnels on|off
                        Advanced › Answer tunnels on this computer: a Cloudflare Tunnel,
                        Tailscale Funnel or ngrok to the gateway's port is answered with
                        a gateway key while sharing is off; it still listens on 127.0.0.1
    sparrow lan localkey on|off
                        Advanced › Require a key on this computer: apps on this computer
                        reach the gateway only with a key; every agent sparrow connected
                        is given it
  The sparrow serving the gateway moves at once. SPARROW_ADDR, when set, is where it
  listens whatever is set here; in Docker, publish the port as -p 127.0.0.1:3425:3425
  to keep it on the host.`

func lanCmd(args []string) error {
	if len(args) > 0 && args[0] == "tunnels" {
		return tunnelsCmd(args[1:])
	}
	if len(args) > 0 && args[0] == "localkey" {
		return localKeyCmd(args[1:])
	}
	if len(args) > 1 {
		return errors.New(lanUsage)
	}
	if len(args) == 1 {
		switch args[0] {
		case "on", "off":
			if err := access.ConfigureLAN(args[0] == "on", false); err != nil {
				return err
			}
		case "status":
		default:
			return fmt.Errorf("unknown %q\n%s", args[0], lanUsage)
		}
	}
	return lanStatus()
}

// tunnelsCmd turns Advanced › Answer tunnels on this computer on or off
// (settings.Tunnels), or says whether it is on.
func tunnelsCmd(args []string) error {
	if len(args) > 1 {
		return errors.New(lanUsage)
	}
	if len(args) == 1 {
		switch args[0] {
		case "on", "off":
			if err := settings.SetTunnels(args[0] == "on"); err != nil {
				return err
			}
		case "status":
		default:
			return fmt.Errorf("unknown %q\n%s", args[0], lanUsage)
		}
	}
	return lanStatus()
}

// localKeyCmd turns Advanced › Require a key on this computer on or off
// (settings.LocalKey, mrchi110108 on X), setting again every agent magpie
// connected, or says whether it is on.
func localKeyCmd(args []string) error {
	if len(args) > 1 {
		return errors.New(lanUsage)
	}
	if len(args) == 1 {
		switch args[0] {
		case "on", "off":
			on := args[0] == "on"
			if on && gateway.LocalKey() == "" {
				return errors.New("sparrow couldn't make the key for this computer's apps in its folder")
			}
			if err := settings.SetLocalKey(on); err != nil {
				return err
			}
		case "status":
		default:
			return fmt.Errorf("unknown %q\n%s", args[0], lanUsage)
		}
	}
	return lanStatus()
}

func lanStatus() error {
	s := settings.Load()
	if s.LAN {
		fmt.Println("Share on local network: on")
	} else {
		fmt.Println("Share on local network: off")
	}
	if s.Tunnels {
		fmt.Println("Answer tunnels on this computer: on (a gateway key is required)")
	} else {
		fmt.Println("Answer tunnels on this computer: off")
	}
	if s.LocalKey {
		fmt.Println("Require a key on this computer: on")
	} else {
		fmt.Println("Require a key on this computer: off")
	}
	env := os.Getenv("SPARROW_ADDR")
	if env != "" && gateway.OnNetwork() {
		fmt.Printf("SPARROW_ADDR=%s has the gateway listen on the network whatever is set here: set it to 127.0.0.1:%s, or unset it, and restart sparrow to keep the gateway on this computer\n", env, gateway.Port())
	}
	if l, ok := gateway.ReadListening(); ok {
		fmt.Printf("the gateway listens on %s (%s, pid %d)\n", l.Addr, l.Serves, l.Pid)
	} else {
		fmt.Println("no sparrow serves the gateway now")
	}
	return nil
}
