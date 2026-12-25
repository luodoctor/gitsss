// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package doctor

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPortBindable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port

	assert.Error(t, portBindable("127.0.0.1", port), "an occupied port must not be reported as bindable")
	require.NoError(t, listener.Close())

	assert.NoError(t, portBindable("127.0.0.1", port), "a released port must be bindable again")
}

func TestPortBindableRejectsInvalidPort(t *testing.T) {
	assert.Error(t, portBindable("127.0.0.1", 0))
	assert.Error(t, portBindable("127.0.0.1", 70000))
}
