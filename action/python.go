package action

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"fmt"
	"os/exec"
	"regexp"

	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

// pythonModuleNameRegex is regexp for Python module name validation
var pythonModuleNameRegex = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z_][a-zA-Z0-9_]*)*$`)

// ////////////////////////////////////////////////////////////////////////////////// //

// Python2Package is action processor for "python2-package"
func Python2Package(action *recipe.Action) error {
	pkg, err := action.GetS(0)

	if err != nil {
		return err
	}

	if !pythonModuleNameRegex.MatchString(pkg) {
		return fmt.Errorf("Invalid Python2 module name %q", pkg)
	}

	if checkPythonPackageLoad(2, pkg) != nil {
		return fmt.Errorf("Python2 package %s cannot be loaded", pkg)
	}

	return nil
}

// Python3Package is action processor for "python3-package"
func Python3Package(action *recipe.Action) error {
	pkg, err := action.GetS(0)

	if err != nil {
		return err
	}

	if !pythonModuleNameRegex.MatchString(pkg) {
		return fmt.Errorf("Invalid Python3 module name %q", pkg)
	}

	if checkPythonPackageLoad(3, pkg) != nil {
		return fmt.Errorf("Python3 package %s cannot be loaded", pkg)
	}

	return nil
}

// ////////////////////////////////////////////////////////////////////////////////// //

// checkPythonPackageLoad returns true if package can be loaded
func checkPythonPackageLoad(pythonVersion int, moduleName string) error {
	pythonBinary := "python"

	if pythonVersion == 3 {
		pythonBinary = "python3"
	}

	return exec.Command(pythonBinary, "-c", "import "+moduleName).Run()
}
