package vehicle

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/firmwareversion"
)

func control(args []string, in io.Reader) (Object, error) {
	mode := ""
	if len(args) > 0 {
		mode = args[0]
	}
	p, e := profile()
	if e != nil {
		return nil, e
	}
	if mode == "--availability" || mode == "--catalog" {
		if _, _, _, e := vnsProfile(); e != nil {
			return nil, e
		}
	}
	switch mode {
	case "--wake-profile":
		kind := 3
		if p.Name == "Original-X" || p.Name == "Russian-X" {
			kind = 2
		}
		return Object{"status": "ok", "profile": p.Name, "vehicleWakeKind": kind}, nil
	case "--availability":
		s, e := readSnapshot()
		if e != nil {
			return nil, e
		}
		return Object{"status": "ok", "availability": Availability(p, s)}, nil
	case "--catalog":
		commands := []Object{}
		for _, c := range p.Commands {
			parameters := c.Parameters
			if parameters == nil {
				parameters = false
			}
			commands = append(commands, Object{"id": c.ID, "label": c.Label, "available": true, "parameters": parameters})
		}
		return Object{"status": "ok", "commands": commands}, nil
	}
	n, e := newVNS(true)
	if e != nil {
		return nil, e
	}
	read := readSnapshot
	var x *XState
	if !n.IsC {
		x, e = NewXState(n.ReadSignal, n.Lookup)
		if e != nil {
			return nil, e
		}
		read = x.Control
	}
	if mode == "--collect-x" {
		if n.IsC {
			return nil, fail("profile_unavailable")
		}
		for {
			if s, e := x.Public(); e == nil {
				if e = writeJSON(Base+"/snapshot.json", s); e != nil {
					return nil, e
				}
			}
			time.Sleep(170 * time.Millisecond)
		}
	}
	if mode != "" {
		return nil, fail("invalid")
	}
	lock, e := lockCommand()
	if e != nil {
		return nil, e
	}
	defer lock.Close()
	q, e := readRequest(in)
	if e != nil {
		return nil, e
	}
	engine := Engine{Read: read, Send: n.Send, Deadline: func(t time.Time) { n.deadline = t }, Now: time.Now, Sleep: time.Sleep}
	return engine.Execute(p, q)
}

// Run keeps the existing private selector protocol; no interpreter or source loader.
func Run(args []string, in io.Reader, out, errOut io.Writer) (code int) {
	mode := ""
	if len(args) > 0 {
		mode = args[0]
		args = args[1:]
	}
	defer func() {
		if recover() != nil {
			fmt.Fprintln(errOut, "native operation failed")
			code = 1
		}
	}()
	var result Object
	var err error
	switch mode {
	case "r00":
		_, err = Profiles()
		if err == nil {
			return 0
		}
	case "r01":
		result, err = control(args, in)
	case "r02":
		probe := len(args) == 1 && args[0] == "--probe"
		var q Request
		if !probe {
			q, err = readRequest(in)
		}
		if err == nil {
			result, err = battery(q, probe)
		}
	case "r03":
		option := ""
		if len(args) > 0 {
			option = args[0]
		}
		err = smsOverlay(option)
		if err == nil {
			fmt.Fprintln(out, "DONE: OEM SMS Unicode interface ready")
			return 0
		}
	case "r04":
		err = receiveSMS(out, errOut)
	case "r05":
		result, err = location()
		if err == nil {
			_ = json.NewEncoder(out).Encode(result)
			return 0
		}
	case "r09":
		err = versionOperation(len(args) > 0 && args[0] == "restore")
		if err == nil {
			fmt.Fprintln(out, "DONE: Version presentation ready")
			return 0
		}
	case "r10", "r11":
		if len(args) != 1 {
			err = fail("I103")
		} else {
			var raw []byte
			raw, err = os.ReadFile(args[0])
			if err == nil {
				var v string
				if mode == "r11" {
					v, err = firmwareversion.Value(raw, firmwareversion.OEM)
				} else {
					_, v, err = firmwareversion.Profile(raw)
				}
				if err == nil {
					fmt.Fprintln(out, v)
					return 0
				}
			}
		}
	case "r08":
		result, err = presentation(args)
	case "r06":
		if len(args) != 2 {
			err = fail("I310")
		} else {
			var reboot bool
			reboot, err = applyRadio(args[0], args[1])
			if err == nil {
				if reboot {
					fmt.Fprintln(out, "VI_RADIO_REBOOT")
				} else {
					fmt.Fprintln(out, "VI_RADIO_READY")
				}
				return 0
			}
		}
	default:
		err = fail("invalid")
	}
	if err != nil {
		result = failure(err)
	}
	if mode == "r01" || mode == "r02" || mode == "r08" {
		fmt.Fprint(out, "VI_RESULT ")
		_ = json.NewEncoder(out).Encode(result)
		switch result["status"] {
		case "ok", "ready", "accepted", "confirmed", "already":
			return 0
		}
		return 1
	}
	message := "native operation failed"
	if mode == "r06" {
		message = "I310"
	}
	if f, ok := err.(*Failure); ok && len(f.Status) == 4 && f.Status[0] == 'I' {
		message = f.Status
	}
	fmt.Fprintln(errOut, "ERROR: "+message)
	return 1
}
