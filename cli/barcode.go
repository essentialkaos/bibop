package cli

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"crypto/sha256"
	"fmt"
	"os/exec"

	"github.com/essentialkaos/ek/v14/env"
	"github.com/essentialkaos/ek/v14/fmtutil/barcode"
	"github.com/essentialkaos/ek/v14/hashutil"

	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

// printBarcode prints barcode based on list of installed packages and recipe content
func printBarcode(r *recipe.Recipe) {
	pkgsInfo, err := getPackagesInfo(r.Packages)

	if err != nil {
		printErrorAndExit(err.Error())
	}

	recipeHash := hashutil.File(r.File, sha256.New())

	if recipeHash.IsEmpty() {
		printErrorAndExit(fmt.Sprintf("Can't read recipe file %q", r.File))
	}

	fmt.Println(barcode.Dots(
		append(pkgsInfo, []byte(recipeHash)...),
	))
}

// ////////////////////////////////////////////////////////////////////////////////// //

// getPackagesInfo returns unique info about installed packages
func getPackagesInfo(pkgs []string) ([]byte, error) {
	if len(pkgs) == 0 {
		return []byte{}, nil
	}

	switch {
	case env.Which("rpm") != "":
		return getRPMPackagesInfo(pkgs)
	case env.Which("dpkg") != "":
		return getDEBPackagesInfo(pkgs)
	}

	return []byte{}, fmt.Errorf("Can't generate barcode for current system")
}

// getRPMPackagesInfo returns info about installed packages from rpm
func getRPMPackagesInfo(pkgs []string) ([]byte, error) {
	cmd := exec.Command("rpm", "-q", "--qf", "%{pkgid}\n")
	cmd.Env = []string{"LC_ALL=C"}
	cmd.Args = append(cmd.Args, "--")
	cmd.Args = append(cmd.Args, pkgs...)

	output, err := cmd.Output()

	if err != nil && len(output) == 0 {
		return nil, fmt.Errorf("Can't get RPM packages info: %v", err)
	}

	return output, nil
}

// getDEBPackagesChecksums returns info about installed packages from apt
func getDEBPackagesInfo(pkgs []string) ([]byte, error) {
	cmd := exec.Command("apt-cache", "show")
	cmd.Env = []string{"LC_ALL=C"}
	cmd.Args = append(cmd.Args, pkgs...)

	output, err := cmd.Output()

	if err != nil && len(output) == 0 {
		return nil, fmt.Errorf("Can't get DEB packages info: %v", err)
	}

	return output, nil
}
