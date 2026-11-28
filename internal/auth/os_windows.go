//go:build windows && !e2efake

package auth

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	advapi32   = syscall.NewLazyDLL("advapi32.dll")
	logonUserW = advapi32.NewProc("LogonUserW")
)

const (
	logon32LogonInteractive      = 2
	logon32LogonNetwork          = 3
	logon32LogonNetworkCleartext = 8
	logon32ProviderDefault       = 0
)

// logonTypes is the order in which we attempt LogonUserW. Interactive matches
// the right most local-account users actually have; network and
// network-cleartext cover service-style accounts and machines where the
// interactive logon right is restricted. The first one that succeeds wins.
var logonTypes = []uintptr{
	logon32LogonInteractive,
	logon32LogonNetwork,
	logon32LogonNetworkCleartext,
}

// Authenticate verifies credentials against Windows local accounts via
// LogonUserW. The username may be entered bare ("John"), down-level
// ("COMPUTER\John" or "DOMAIN\John"), or as a UPN ("john@domain") — os/user
// hands us the down-level form, so the admin roster and login form both carry
// it. We split the domain back out because LogonUserW rejects a username that
// embeds a domain when a separate domain argument is also supplied.
func Authenticate(username, password string) error {
	domain, user := splitDomain(username)

	uPtr, err := syscall.UTF16PtrFromString(user)
	if err != nil {
		return fmt.Errorf("authentication failed")
	}
	dPtr, err := syscall.UTF16PtrFromString(domain)
	if err != nil {
		return fmt.Errorf("authentication failed")
	}
	pPtr, err := syscall.UTF16PtrFromString(password)
	if err != nil {
		return fmt.Errorf("authentication failed")
	}

	for _, lt := range logonTypes {
		var token syscall.Handle
		ret, _, _ := logonUserW.Call(
			uintptr(unsafe.Pointer(uPtr)),
			uintptr(unsafe.Pointer(dPtr)),
			uintptr(unsafe.Pointer(pPtr)),
			lt,
			logon32ProviderDefault,
			uintptr(unsafe.Pointer(&token)),
		)
		if ret != 0 {
			syscall.CloseHandle(token)
			return nil
		}
	}
	return fmt.Errorf("authentication failed")
}

// splitDomain separates a Windows username into its domain and account parts.
// "DOMAIN\user" -> ("DOMAIN", "user"); "user@domain" is left as a UPN with an
// empty domain (LogonUserW resolves it); a bare "user" gets the "." local
// domain.
func splitDomain(username string) (domain, user string) {
	if i := strings.LastIndex(username, `\`); i >= 0 {
		return username[:i], username[i+1:]
	}
	if strings.Contains(username, "@") {
		return "", username // UPN: pass whole, no separate domain
	}
	return ".", username // bare name: local machine
}
