//go:build linux
// +build linux

package runcexecutor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/containerd/containerd/mount"
	"github.com/docker/docker/pkg/idtools"
	"github.com/moby/buildkit/executor"
	resourcestypes "github.com/moby/buildkit/executor/resources/types"
	"github.com/moby/buildkit/solver/pb"
	"github.com/moby/buildkit/util/network"
	specs "github.com/opencontainers/runtime-spec/specs-go"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestRuncRunInvalidContainerID(t *testing.T) {
	t.Parallel()

	tmpdir := t.TempDir()
	root := filepath.Join(tmpdir, "executor")
	require.NoError(t, os.MkdirAll(root, 0o711))

	for _, id := range []string{"../escape1", "a/../../escape2"} {
		// the runc bundle directory would be created at this location outside of the executor root
		provider := &escapeCheckProvider{escapeDir: filepath.Join(root, id)}
		w := &runcExecutor{
			root:             root,
			running:          make(map[string]chan error),
			networkProviders: map[pb.NetMode]network.Provider{pb.NetMode_UNSET: provider},
		}
		_, err := w.Run(context.TODO(), id, executor.Mount{Src: &emptyMountable{}}, nil, executor.ProcessInfo{}, nil)
		require.ErrorContains(t, err, "invalid container id", "id %q", id)
		require.False(t, provider.created, "network namespace created for id %q", id)
		require.False(t, provider.escaped, "bundle for id %q created outside of executor root", id)
		require.Empty(t, w.running)
		_, err = os.Stat(provider.escapeDir)
		require.True(t, os.IsNotExist(err), "unexpected %s", provider.escapeDir)
	}
}

type escapeCheckProvider struct {
	escapeDir string
	created   bool
	escaped   bool
}

func (p *escapeCheckProvider) New(context.Context, string) (network.Namespace, error) {
	p.created = true
	return &escapeCheckNamespace{p: p}, nil
}

func (p *escapeCheckProvider) Close() error {
	return nil
}

type escapeCheckNamespace struct {
	p *escapeCheckProvider
}

// Set is called after the container bundle has been prepared, record if
// it was placed outside of the executor root and stop before running runc.
func (n *escapeCheckNamespace) Set(*specs.Spec) error {
	if _, err := os.Stat(n.p.escapeDir); err == nil {
		n.p.escaped = true
	}
	return errors.New("stop before starting the container")
}

func (n *escapeCheckNamespace) Close() error {
	return nil
}

func (n *escapeCheckNamespace) Sample() (*resourcestypes.NetworkSample, error) {
	return nil, nil
}

type emptyMountable struct{}

func (m *emptyMountable) Mount(context.Context, bool) (executor.MountableRef, error) {
	return &emptyMountableRef{}, nil
}

type emptyMountableRef struct{}

func (m *emptyMountableRef) Mount() ([]mount.Mount, func() error, error) {
	return nil, nil, nil
}

func (m *emptyMountableRef) IdentityMapping() *idtools.IdentityMapping {
	return nil
}
