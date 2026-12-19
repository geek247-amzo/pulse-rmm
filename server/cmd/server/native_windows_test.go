package main

import (
	"golang.org/x/sys/windows"
	"strings"
	"testing"
)

func checkLegacyProtection(t *testing.T, path string) {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")(A;;FA;;;SY)")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Replace(sd.String(), "D:PAI(", "D:P(", 1) != expected.String() {
		t.Errorf("unexpected Windows DACL %s", sd.String())
	}
}
