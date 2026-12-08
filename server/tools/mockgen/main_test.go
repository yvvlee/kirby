package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGenerateTracksAddedAndRemovedInterfaces(t *testing.T) {
	source, err := os.MkdirTemp(".", "mockgen-fixture-")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(source)) })
	destination := t.TempDir()
	writeSource(t, source, "first.go", `package fixture
 type First interface { Call() error }
 type hidden interface { Secret() }
 type Data struct{}
 `)
	writeSource(t, source, "ignored.go", "//go:build mockgenexcluded\n\npackage fixture\ntype Excluded interface { Ignore() }\n")
	writeSource(t, source, "fixture_test.go", "package fixture\ntype TestOnly interface { Ignore() }\n")
	args := []string{"-source", "./" + source, "-destination", destination}
	require.NoError(t, run(args))
	mocks := readSource(t, destination, "mock_gen.go")
	require.Contains(t, mocks, "func NewMockFirst(")
	require.NotContains(t, mocks, "Mockhidden")
	require.NotContains(t, mocks, "MockData")
	require.NotContains(t, mocks, "MockExcluded")
	require.NotContains(t, mocks, "MockTestOnly")

	writeSource(t, source, "added.go", `package fixture
 type Added interface { First; Read() string }
 `)
	require.NoError(t, run(args))
	mocks = readSource(t, destination, "mock_gen.go")
	require.Contains(t, mocks, "func NewMockAdded(")
	require.Contains(t, mocks, "func (m *MockAdded) Call(")
	provider := readSource(t, destination, "provider_gen.go")
	require.Contains(t, provider, "NewMockFirst, wire.Bind(new(source.First), new(*MockFirst))")
	require.Contains(t, provider, "NewMockAdded, wire.Bind(new(source.Added), new(*MockAdded))")

	require.NoError(t, run(args))
	require.Equal(t, mocks, readSource(t, destination, "mock_gen.go"))
	require.Equal(t, provider, readSource(t, destination, "provider_gen.go"))
	require.NoError(t, os.Remove(filepath.Join(source, "added.go")))
	require.NoError(t, run(args))
	require.NotContains(t, readSource(t, destination, "mock_gen.go"), "MockAdded")
	require.NotContains(t, readSource(t, destination, "provider_gen.go"), "MockAdded")
}

func TestDecodePackageRejectsMultiplePackages(t *testing.T) {
	_, err := decodePackage([]byte(`{"Name":"first"} {"Name":"second"}`))
	require.EqualError(t, err, "source must identify exactly one Go package")
}

func TestGenerateRejectsEmptyPackage(t *testing.T) {
	directory := t.TempDir()
	writeSource(t, directory, "data.go", "package fixture\ntype Data struct{}\n")
	err := generate(packageInfo{
		Dir:        directory,
		ImportPath: "example.test/fixture",
		GoFiles:    []string{"data.go"},
	}, "")
	require.EqualError(t, err, "package example.test/fixture has no exported interface declarations")
}

func writeSource(t *testing.T, directory, name, source string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(directory, name), []byte(source), 0o600))
}

func readSource(t *testing.T, directory, name string) string {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join(directory, name))
	require.NoError(t, err)
	return string(contents)
}

func TestGenerateAllDiscoversNewPackagesAndSkipsGeneratedMocks(t *testing.T) {
	root, err := os.MkdirTemp(".", "mockgen-packages-")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(root)) })
	first := filepath.Join(root, "first")
	require.NoError(t, os.MkdirAll(first, 0o700))
	writeSource(t, first, "first.go", "package first\ntype Reader interface { Read() error }\n")
	empty := filepath.Join(root, "empty")
	require.NoError(t, os.MkdirAll(empty, 0o700))
	writeSource(t, empty, "empty.go", "package empty\ntype Value struct{}\n")
	args := []string{"-all", "-source", "./" + root + "/..."}
	require.NoError(t, run(args))
	require.FileExists(t, filepath.Join(first, "mock_first", "mock_gen.go"))
	require.NoDirExists(t, filepath.Join(empty, "mock_empty"))
	second := filepath.Join(root, "second")
	require.NoError(t, os.MkdirAll(second, 0o700))
	writeSource(t, second, "second.go", "package second\ntype Writer interface { Write() error }\n")
	// A generated-package directory must never become a new source package.
	generated := filepath.Join(first, "mock_first")
	writeSource(t, generated, "extra.go", "package mock_first\ntype Recorder interface { Record() }\n")
	require.NoError(t, run(args))
	require.FileExists(t, filepath.Join(second, "mock_second", "provider_gen.go"))
	require.NoDirExists(t, filepath.Join(generated, "mock_mock_first"))
}
