package executor

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/essentialkaos/ek/v14/env"
	"github.com/essentialkaos/ek/v14/fsutil"
	"github.com/essentialkaos/ek/v14/strutil"
	"github.com/essentialkaos/ek/v14/system"

	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

// checkRecipeWorkingDir checks recipe working dir
func checkRecipeWorkingDir(r *recipe.Recipe) error {
	switch {
	case !fsutil.IsExist(r.Dir):
		return fmt.Errorf("Directory %s doesn't exist", r.Dir)
	case !fsutil.IsDir(r.Dir):
		return fmt.Errorf("%s is not a directory", r.Dir)
	case !fsutil.IsReadable(r.Dir):
		return fmt.Errorf("Directory %s is not readable", r.Dir)
	}

	return nil
}

// checkRecipePrivileges checks user privileges
func checkRecipePrivileges(r *recipe.Recipe) error {
	if !r.RequireRoot {
		return nil
	}

	curUser, err := system.CurrentUser(true)

	if err != nil {
		return fmt.Errorf("Can't check user privileges: %v", err)
	}

	if !curUser.IsRoot() {
		return fmt.Errorf("This recipe require root privileges")
	}

	return nil
}

// checkRecipeTags checks tags
func checkRecipeTags(r *recipe.Recipe, tags []string) []error {
	if len(tags) == 0 || slices.Contains(tags, "*") {
		return nil
	}

	var knownTags []string

	for _, c := range r.Commands {
		if c.Tag != "" {
			knownTags = append(knownTags, c.Tag)
		}
	}

	var errs []error

	for _, tag := range tags {
		if !slices.Contains(knownTags, tag) {
			errs = append(errs, fmt.Errorf("This recipe doesn't contain command with tag '%s'", tag))
		}
	}

	return errs
}

// checkRecipeVariables checks recipe for unknown variables
func checkRecipeVariables(r *recipe.Recipe) []error {
	var errs []error

	knownVars := append(recipe.DynamicVariables[:0:0], recipe.DynamicVariables...)
	varRegex := regexp.MustCompile(`\{([a-zA-Z0-9_-]+)\}`)

	for _, c := range r.Commands {
		submatch := varRegex.FindAllStringSubmatch(c.GetCmdline(), -1)

		if len(submatch) != 0 {
			errs = append(errs, convertSubmatchToErrors(nil, submatch, c.Line)...)
		}

		submatch = varRegex.FindAllStringSubmatch(c.User, -1)

		if len(submatch) != 0 {
			errs = append(errs, convertSubmatchToErrors(nil, submatch, c.Line)...)
		}

		for _, a := range c.Actions {
			knownVars = append(knownVars, getDynamicVars(a)...)

			for argIndex := range a.Arguments {
				arg, _ := a.GetS(argIndex)

				submatch = varRegex.FindAllStringSubmatch(arg, -1)

				if len(submatch) != 0 {
					errs = append(errs, convertSubmatchToErrors(knownVars, submatch, a.Line)...)
				}
			}
		}
	}

	return errs
}

// checkPackages checks if required packages are installed on the system
func checkPackages(r *recipe.Recipe) []error {
	if len(r.Packages) == 0 {
		return nil
	}

	switch {
	case env.Which("rpm") != "":
		return checkRPMPackages(r.Packages)
	case env.Which("dpkg") != "":
		return checkDEBPackages(r.Packages)
	}

	return []error{errors.New("Can't check required packages availability: Unsupported OS")}
}

// checkDependencies checks if all required binaries are present on the system
func checkDependencies(r *recipe.Recipe) []error {
	var errs []error

	binCache := make(map[string]bool)

	for _, c := range r.Commands {
		for _, a := range c.Actions {
			var binary string

			switch a.Name {
			case recipe.ACTION_SERVICE_PRESENT:
				binary = "systemctl"
			case recipe.ACTION_SERVICE_ENABLED:
				binary = "systemctl"
			case recipe.ACTION_SERVICE_WORKS:
				binary = "systemctl"
			case recipe.ACTION_WAIT_SERVICE:
				binary = "systemctl"
			case recipe.ACTION_LIB_LOADED:
				binary = "ldconfig"
			case recipe.ACTION_LIB_CONFIG:
				binary = "pkg-config"
			case recipe.ACTION_LIB_LINKED:
				binary = "readelf"
			case recipe.ACTION_LIB_RPATH:
				binary = "readelf"
			case recipe.ACTION_LIB_SONAME:
				binary = "readelf"
			case recipe.ACTION_LIB_EXPORTED:
				binary = "nm"
			case recipe.ACTION_PYTHON2_PACKAGE:
				binary = "python"
			case recipe.ACTION_PYTHON3_PACKAGE:
				binary = "python3"
			}

			if !hasBinary(binCache, binary) {
				errs = append(errs, fmt.Errorf(
					"Line %d: Action %q requires %q binary", a.Line, a.Name, binary,
				))
			}
		}
	}

	return errs
}

// hasBinary checks if binary is present on the system
func hasBinary(binCache map[string]bool, binary string) bool {
	isExist, ok := binCache[binary]

	if ok {
		return isExist
	}

	binCache[binary] = env.Which(binary) != ""

	return binCache[binary]
}

// getDynamicVars returns slice with dynamic vars
func getDynamicVars(a *recipe.Action) []string {
	switch a.Name {
	case recipe.ACTION_CHECKSUM_READ:
		v, _ := a.GetS(1)
		return []string{v}
	default:
		return nil
	}
}

// convertSubmatchToErrors convert slice with submatch data to error slice
func convertSubmatchToErrors(knownVars []string, data [][]string, line int) []error {
	var errs []error

	for _, match := range data {
		if slices.Contains(knownVars, match[1]) {
			continue
		}

		errs = append(errs, fmt.Errorf("Line %d: Can't find variable with name %q", line, match[1]))
	}

	return errs
}

// checkRPMPackages checks if rpm packages are installed
func checkRPMPackages(pkgs []string) []error {
	cmd := exec.Command("rpm", "-q", "--queryformat", "%{name}\n")
	cmd.Env = []string{"LC_ALL=C"}
	cmd.Args = append(cmd.Args, "--")
	cmd.Args = append(cmd.Args, pkgs...)

	output, err := cmd.Output()

	// rpm exits with a non-zero code if any package is missing, but still prints
	// the missing packages to stdout, so fail only when there is no output at all
	if err != nil && len(output) == 0 {
		return []error{fmt.Errorf("Can't check RPM packages: %v", err)}
	}

	var errs []error

	for _, pkgInfo := range strings.Split(string(output), "\n") {
		if strings.Contains(pkgInfo, " ") {
			pkgName := strutil.ReadField(pkgInfo, 1, true)
			errs = append(errs, fmt.Errorf("Package %s is not installed", pkgName))
		}
	}

	return errs
}

// checkDEBPackages checks if deb packages are installed
func checkDEBPackages(pkgs []string) []error {
	cmd := exec.Command("dpkg-query", "-l")
	cmd.Env = []string{"LC_ALL=C"}
	cmd.Args = append(cmd.Args, pkgs...)

	// dpkg-query prints "no packages found matching X" for missing packages, so
	// capture both streams to be sure nothing is missed
	output, err := cmd.CombinedOutput()

	var errs []error

	for _, pkgInfo := range strings.Split(string(output), "\n") {
		if strings.Contains(pkgInfo, "no packages found") {
			pkgName := strutil.Exclude(pkgInfo, "dpkg-query: ")
			pkgName = strutil.Exclude(pkgName, "no packages found matching ")
			errs = append(errs, fmt.Errorf("Package %s is not installed", pkgName))
		}
	}

	// If the command failed but we didn't get a clear "not installed" answer,
	// report the tool failure instead of silently passing
	if err != nil && len(errs) == 0 {
		return []error{fmt.Errorf("Can't check DEB packages: %v", err)}
	}

	return errs
}
