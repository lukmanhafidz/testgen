package resolver

import (
	"path/filepath"
	"testing"

	"github.com/lukmanhafidz/testgen/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func baseTestConfig(t *testing.T) models.GenConfig {
	t.Helper()
	root, err := filepath.Abs("..")
	require.NoError(t, err)
	return models.GenConfig{
		CurrentDir: root,
		MainPkg:    "github.com/lukmanhafidz/testgen",
		ScanMocks:  true,
	}
}

func TestBuildMockIndex_AutoScan(t *testing.T) {
	cfg := baseTestConfig(t)
	cfg.CurrentDir = filepath.Join(cfg.CurrentDir, "examples", "aggregate")
	cfg.MainPkg = cfg.MainPkg + "/examples/aggregate"
	idx, err := BuildMockIndex(cfg)
	require.NoError(t, err)

	pg, ok := idx.Lookup("PostgreRepository", cfg.MainPkg+"/repositories/postgre")
	require.True(t, ok)
	assert.Equal(t, "MockPostgreRepository", pg.TypeName)
	assert.Equal(t, "NewMockPostgreRepository", pg.CtorName)
	assert.Equal(t, tierAutoScan, pg.Tier)

	rd, ok := idx.Lookup("RedisRepository", cfg.MainPkg+"/repositories/redis")
	require.True(t, ok)
	assert.Equal(t, "MockRedisRepository", rd.TypeName)
	assert.Equal(t, "NewMockRedisRepository", rd.CtorName)
	assert.Equal(t, tierAutoScan, rd.Tier)

	_, foundMars := idx.Lookup("HostMarsInterface", cfg.MainPkg+"/hosts/mars")
	assert.False(t, foundMars, "testmocks directory should not be auto-scanned")
}

func TestBuildMockIndex_ManualDir(t *testing.T) {
	cfg := baseTestConfig(t)
	cfg.MockInputs = []string{"examples/aggregate/testmocks"}

	idx, err := BuildMockIndex(cfg)
	require.NoError(t, err)

	mars, ok := idx.Lookup("HostMarsInterface", cfg.MainPkg+"/examples/aggregate/hosts/mars")
	require.True(t, ok)
	assert.Equal(t, "MockHostMarsInterface", mars.TypeName)
	assert.Equal(t, "NewMockHostMarsInterface", mars.CtorName)
	assert.Equal(t, "testmocks", mars.PkgName)
	assert.Equal(t, tierManual, mars.Tier)
}

func TestBuildMockIndex_ScanDisabledNoInputs(t *testing.T) {
	cfg := baseTestConfig(t)
	cfg.ScanMocks = false

	idx, err := BuildMockIndex(cfg)
	require.NoError(t, err)

	_, foundPG := idx.Lookup("PostgreRepository", cfg.MainPkg+"/examples/aggregate/repositories/postgre")
	_, foundRD := idx.Lookup("RedisRepository", cfg.MainPkg+"/examples/aggregate/repositories/redis")
	_, foundMars := idx.Lookup("HostMarsInterface", cfg.MainPkg+"/examples/aggregate/hosts/mars")
	assert.False(t, foundPG)
	assert.False(t, foundRD)
	assert.False(t, foundMars)
}

func TestBuildMockIndex_ExplicitMapping(t *testing.T) {
	cfg := baseTestConfig(t)
	cfg.ScanMocks = false
	cfg.MockInputs = []string{"HostMarsInterface=examples/aggregate/testmocks/mars_mock.go"}

	idx, err := BuildMockIndex(cfg)
	require.NoError(t, err)

	mars, ok := idx.LookupExplicit("HostMarsInterface")
	require.True(t, ok)
	assert.Equal(t, "MockHostMarsInterface", mars.TypeName)
	assert.Equal(t, "NewMockHostMarsInterface", mars.CtorName)
	assert.Equal(t, tierExplicit, mars.Tier)
}
