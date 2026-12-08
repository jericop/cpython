package main

import (
	"reflect"
	"testing"

	"github.com/paketo-buildpacks/libdependency/versionology"
	"github.com/paketo-buildpacks/packit/v2/cargo"
)

func TestParseBackfillTargets(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    []string
		wantErr bool
	}{
		{name: "one target", value: "resolute", want: []string{"resolute"}},
		{name: "several targets with spaces", value: "resolute, noble", want: []string{"resolute", "noble"}},
		{name: "empty items are dropped", value: "resolute,,", want: []string{"resolute"}},
		{name: "all is every supported target", value: "all", want: []string{"resolute", "noble", "jammy", "NONE"}},
		{name: "all ignores case and spaces", value: " ALL ", want: []string{"resolute", "noble", "jammy", "NONE"}},
		{name: "unknown target", value: "plucky", wantErr: true},
		{name: "only separators", value: " , ", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseBackfillTargets(tt.value)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseBackfillTargets(%q) error = %v, wantErr %v", tt.value, err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseBackfillTargets(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func existingDependency(version, os, arch string, stacks ...string) versionology.Dependency {
	return versionology.Dependency{
		ConfigMetadataDependency: cargo.ConfigMetadataDependency{
			ID:      "python",
			Version: version,
			OS:      os,
			Arch:    arch,
			Stacks:  stacks,
		},
	}
}

func TestMissingPlatformStackTargets(t *testing.T) {
	const resolute = "io.buildpacks.stacks.resolute"
	const noble = "io.buildpacks.stacks.noble"

	tests := []struct {
		name     string
		existing []versionology.Dependency
		version  string
		targets  []string
		want     []PlatformStackTarget
	}{
		{
			name: "version without resolute is missing both architectures",
			existing: []versionology.Dependency{
				existingDependency("3.14.10", "linux", "amd64", noble),
				existingDependency("3.14.10", "linux", "arm64", noble),
			},
			version: "3.14.10",
			targets: []string{"resolute"},
			want: []PlatformStackTarget{
				{stacks: []string{resolute}, target: "resolute", os: "linux", arch: "amd64"},
				{stacks: []string{resolute}, target: "resolute", os: "linux", arch: "arm64"},
			},
		},
		{
			name: "only the missing architecture is returned",
			existing: []versionology.Dependency{
				existingDependency("3.14.10", "linux", "amd64", resolute),
			},
			version: "3.14.10",
			targets: []string{"resolute"},
			want: []PlatformStackTarget{
				{stacks: []string{resolute}, target: "resolute", os: "linux", arch: "arm64"},
			},
		},
		{
			name: "a version that has every target needs nothing",
			existing: []versionology.Dependency{
				existingDependency("3.14.10", "linux", "amd64", resolute),
				existingDependency("3.14.10", "linux", "arm64", resolute),
			},
			version: "3.14.10",
			targets: []string{"resolute"},
		},
		{
			name: "another version having resolute does not count",
			existing: []versionology.Dependency{
				existingDependency("3.14.9", "linux", "amd64", resolute),
				existingDependency("3.14.9", "linux", "arm64", resolute),
			},
			version: "3.14.10",
			targets: []string{"resolute"},
			want: []PlatformStackTarget{
				{stacks: []string{resolute}, target: "resolute", os: "linux", arch: "amd64"},
				{stacks: []string{resolute}, target: "resolute", os: "linux", arch: "arm64"},
			},
		},
		{
			name:     "targets that were not asked for are ignored",
			existing: nil,
			version:  "3.14.10",
			targets:  []string{"noble"},
			want: []PlatformStackTarget{
				{stacks: []string{noble}, target: "noble", os: "linux", arch: "amd64"},
				{stacks: []string{noble}, target: "noble", os: "linux", arch: "arm64"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := missingPlatformStackTargets(tt.existing, tt.version, tt.targets)

			// getSuportedPlatformStackTargets iterates a map, so compare as sets.
			if len(got) != len(tt.want) {
				t.Fatalf("got %d targets %v, want %d %v", len(got), got, len(tt.want), tt.want)
			}
			for _, want := range tt.want {
				if !containsPlatformStackTarget(got, want) {
					t.Errorf("missing %v in %v", want, got)
				}
			}
		})
	}
}

func containsPlatformStackTarget(list []PlatformStackTarget, want PlatformStackTarget) bool {
	for _, item := range list {
		if reflect.DeepEqual(item, want) {
			return true
		}
	}
	return false
}
