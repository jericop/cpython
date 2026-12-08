package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/paketo-buildpacks/libdependency/buildpack_config"
	"github.com/paketo-buildpacks/libdependency/retrieve"
	"github.com/paketo-buildpacks/libdependency/versionology"
	"golang.org/x/exp/slices"
)

// backfillTargetsEnv names the environment variable that switches retrieval
// from "find new versions" to "add missing targets to versions we already
// ship". Its value is a comma separated list of targets, e.g. "resolute".
//
// By default retrieval only returns versions newer than every version in
// buildpack.toml, so a target added to supportedStacks later (e.g. a new
// Ubuntu release) is only built for future versions. Setting this variable
// generates metadata for the missing targets of the existing versions instead.
const backfillTargetsEnv = "BACKFILL_TARGETS"

// backfillAllTargets is the value of BACKFILL_TARGETS that stands for every
// target in supportedStacks, so a newly added target does not have to be named.
const backfillAllTargets = "all"

// parseBackfillTargets splits a comma separated list of targets and rejects
// any target that retrieval does not know how to build. "all" stands for every
// target in supportedStacks.
func parseBackfillTargets(value string) ([]string, error) {
	if strings.EqualFold(strings.TrimSpace(value), backfillAllTargets) {
		var targets []string
		for _, pair := range supportedStacks {
			targets = append(targets, pair.target)
		}
		return targets, nil
	}

	var targets []string
	for _, target := range strings.Split(value, ",") {
		target = strings.TrimSpace(target)
		if target == "" {
			continue
		}

		known := slices.IndexFunc(supportedStacks, func(pair StackAndTargetPair) bool {
			return pair.target == target
		}) >= 0
		if !known {
			return nil, fmt.Errorf("unknown target %q in %s", target, backfillTargetsEnv)
		}
		targets = append(targets, target)
	}

	if len(targets) == 0 {
		return nil, fmt.Errorf("%s does not name any target", backfillTargetsEnv)
	}
	return targets, nil
}

// missingPlatformStackTargets returns the platform/stack/target combinations
// for the given targets that buildpack.toml has no dependency entry for, for
// the given version.
func missingPlatformStackTargets(existing []versionology.Dependency, version string, targets []string) []PlatformStackTarget {
	var missing []PlatformStackTarget

	for _, candidate := range getSuportedPlatformStackTargets() {
		if !slices.Contains(targets, candidate.target) {
			continue
		}

		present := slices.IndexFunc(existing, func(dep versionology.Dependency) bool {
			return dep.ConfigMetadataDependency.Version == version &&
				dep.OS == candidate.os &&
				dep.Arch == candidate.arch &&
				slices.Equal(dep.Stacks, candidate.stacks)
		}) >= 0
		if !present {
			missing = append(missing, candidate)
		}
	}

	return missing
}

// backfillMetadata returns metadata for the missing targets of every version
// already in buildpack.toml.
func backfillMetadata(existing []versionology.Dependency, targets []string) ([]versionology.Dependency, error) {
	backfilled := []versionology.Dependency{}
	seen := map[string]bool{}

	for _, dep := range existing {
		version := dep.ConfigMetadataDependency.Version
		if seen[version] {
			continue
		}
		seen[version] = true

		missing := missingPlatformStackTargets(existing, version, targets)
		if len(missing) == 0 {
			fmt.Printf("Python %s already has every requested target\n", version)
			continue
		}

		generated, err := generateMetadata(dep)
		if err != nil {
			return nil, fmt.Errorf("could not generate metadata for python %s: %w", version, err)
		}

		for _, candidate := range generated {
			wanted := slices.IndexFunc(missing, func(m PlatformStackTarget) bool {
				return m.target == candidate.Target && m.os == candidate.OS && m.arch == candidate.Arch
			}) >= 0
			if wanted {
				backfilled = append(backfilled, candidate)
			}
		}
	}

	return backfilled, nil
}

// backfill is the BACKFILL_TARGETS counterpart of retrieve.NewMetadata. It
// takes the same --buildpack_toml_path and --output arguments and writes the
// same JSON, so the rest of the dependency workflow is unchanged.
func backfill(targetsValue string) error {
	targets, err := parseBackfillTargets(targetsValue)
	if err != nil {
		return err
	}

	buildpackTomlPath, output := retrieve.FetchArgs()
	if buildpackTomlPath == "" || output == "" {
		return fmt.Errorf("both --buildpack_toml_path and --output are required")
	}

	config, err := buildpack_config.ParseBuildpackToml(buildpackTomlPath)
	if err != nil {
		return err
	}

	existing, err := buildpack_config.GetDependenciesById("python", config)
	if err != nil {
		return err
	}

	backfilled, err := backfillMetadata(existing, targets)
	if err != nil {
		return err
	}

	content, err := json.Marshal(backfilled)
	if err != nil {
		return fmt.Errorf("unable to marshal metadata json: %w", err)
	}

	if err := os.WriteFile(output, content, os.ModePerm); err != nil {
		return fmt.Errorf("cannot write to %s: %w", output, err)
	}

	fmt.Printf("Wrote metadata for %d dependencies to %s\n", len(backfilled), output)
	return nil
}
