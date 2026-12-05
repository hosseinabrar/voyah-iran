package oem

import (
	"context"
	"github.com/godbus/dbus/v5"
	"time"
)

// Owner checks the service behind a live socket without sending vehicle commands.
func Owner(ctx context.Context, c *dbus.Conn, name string, path dbus.ObjectPath) (string, error) {
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var owner string
	err := c.BusObject().CallWithContext(probe, "org.freedesktop.DBus.GetNameOwner", 0, name).Store(&owner)
	if err != nil {
		return "", err
	}
	var doc string
	err = c.Object(name, path).CallWithContext(probe, "org.freedesktop.DBus.Introspectable.Introspect", 0).Store(&doc)
	return owner, err
}
