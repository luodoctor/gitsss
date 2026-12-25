// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package doctor

import (
	"context"
	"net"
	"strconv"

	"github.com/neko233-com/gitsss/modules/log"
	"github.com/neko233-com/gitsss/modules/setting"
)

func init() {
	Register(&Check{
		Title:                      "Check if the HTTP and Git SSH listen ports are usable",
		Name:                       "check-ports",
		IsDefault:                  false,
		Run:                        checkPorts,
		AbortIfFailed:              false,
		SkipDatabaseInitialization: false,
		Priority:                   1,
	})
}

// portBindable reports why a listen address cannot be bound, and nil when it can.
func portBindable(host string, port int) error {
	if port <= 0 || port > 65535 {
		return errPortOutOfRange{port: port}
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	return ln.Close()
}

type errPortOutOfRange struct{ port int }

func (e errPortOutOfRange) Error() string {
	return "port " + strconv.Itoa(e.port) + " is outside 1-65535"
}

func checkListenPort(logger log.Logger, service, host string, port int) {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	if err := portBindable(host, port); err != nil {
		// A running instance owns the port, so this is informational rather than fatal.
		logger.Warn("%s cannot bind %s now: %v", service, addr, err)
		return
	}
	logger.Info("%s can bind %s", service, addr)
}

func checkPorts(_ context.Context, logger log.Logger, _ bool) error {
	httpPort, err := strconv.Atoi(setting.HTTPPort)
	if err != nil {
		logger.Error("server.HTTP_PORT %q is not a number", setting.HTTPPort)
	} else {
		checkListenPort(logger, "HTTP", setting.HTTPAddr, httpPort)
	}

	if setting.SSH.Disabled {
		logger.Info("Git over SSH is disabled by DISABLE_SSH=true")
		return nil
	}
	if setting.SSH.Port == 2222 {
		logger.Warn("Git SSH advertises port 2222, which other Git servers, jump hosts and tools often bind; prefer a dedicated port such as 30000")
	}
	if setting.SSH.Port == 22 {
		logger.Warn("Git SSH advertises port 22, which belongs to the host's own sshd on most systems; prefer a dedicated port such as 30000")
	}
	if setting.SSH.Port != setting.SSH.ListenPort {
		logger.Info("Git SSH advertises port %d and listens on %d, which is expected behind a container or NAT mapping", setting.SSH.Port, setting.SSH.ListenPort)
	}
	if !setting.SSH.StartBuiltinServer {
		logger.Info("Git over SSH uses the system sshd with authorized_keys; the built-in listener is off, so only the advertised port %d is checked", setting.SSH.Port)
		return nil
	}
	checkListenPort(logger, "Git SSH", setting.SSH.ListenHost, setting.SSH.ListenPort)
	return nil
}
