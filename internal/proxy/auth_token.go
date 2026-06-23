package proxy

import (
	"strings"

	"github.com/Resinat/Resin/internal/platform"
)

type proxyCredentialStatus int

const (
	proxyCredentialOK proxyCredentialStatus = iota
	proxyCredentialRequired
	proxyCredentialFailed
)

type proxyCredentialResult struct {
	PlatformName string
	Account      string
	Status       proxyCredentialStatus
}

func effectiveProxyToken(globalToken string, lookup PlatformLookup, platformName string) string {
	if lookup == nil {
		return globalToken
	}

	var plat *platform.Platform
	var ok bool
	if platformName == "" {
		plat, ok = lookup.GetPlatform(platform.DefaultPlatformID)
	} else {
		plat, ok = lookup.GetPlatformByName(platformName)
	}
	if !ok || plat == nil || plat.ProxyToken == "" {
		return globalToken
	}
	return plat.ProxyToken
}

func authenticateCredentialV1(credential string, credentialOK bool, globalToken string, lookup PlatformLookup) proxyCredentialResult {
	if !credentialOK {
		if effectiveProxyToken(globalToken, lookup, "") == "" {
			return proxyCredentialResult{Status: proxyCredentialOK}
		}
		return proxyCredentialResult{Status: proxyCredentialRequired}
	}

	if globalToken == "" {
		token, explicitPlatName, explicitAccount := parseForwardCredentialV1(credential)
		if expectedToken := effectiveProxyToken(globalToken, lookup, explicitPlatName); expectedToken != "" {
			if token != expectedToken {
				return proxyCredentialResult{
					PlatformName: explicitPlatName,
					Account:      explicitAccount,
					Status:       proxyCredentialFailed,
				}
			}
			return proxyCredentialResult{
				PlatformName: explicitPlatName,
				Account:      explicitAccount,
				Status:       proxyCredentialOK,
			}
		}

		platName, account := parseForwardCredentialV1WhenAuthDisabled(credential)
		expectedToken := effectiveProxyToken(globalToken, lookup, platName)
		if expectedToken == "" {
			return proxyCredentialResult{
				PlatformName: platName,
				Account:      account,
				Status:       proxyCredentialOK,
			}
		}

		if explicitPlatName == platName && explicitAccount == account && token == expectedToken {
			return proxyCredentialResult{
				PlatformName: platName,
				Account:      account,
				Status:       proxyCredentialOK,
			}
		}
		if legacyToken, legacyPlatName, legacyAccount, ok := parseLegacyTokenCredential(credential); ok &&
			legacyPlatName == platName && legacyAccount == account && legacyToken == expectedToken {
			return proxyCredentialResult{
				PlatformName: platName,
				Account:      account,
				Status:       proxyCredentialOK,
			}
		}
		return proxyCredentialResult{
			PlatformName: platName,
			Account:      account,
			Status:       proxyCredentialFailed,
		}
	}

	token, platName, account := parseForwardCredentialV1(credential)
	expectedToken := effectiveProxyToken(globalToken, lookup, platName)
	if expectedToken != "" && token != expectedToken {
		return proxyCredentialResult{
			PlatformName: platName,
			Account:      account,
			Status:       proxyCredentialFailed,
		}
	}
	return proxyCredentialResult{
		PlatformName: platName,
		Account:      account,
		Status:       proxyCredentialOK,
	}
}

func authenticateCredentialLegacy(credential string, credentialOK bool, globalToken string, lookup PlatformLookup) proxyCredentialResult {
	if !credentialOK {
		if effectiveProxyToken(globalToken, lookup, "") == "" {
			return proxyCredentialResult{Status: proxyCredentialOK}
		}
		return proxyCredentialResult{Status: proxyCredentialRequired}
	}

	if globalToken == "" {
		if strings.Count(credential, ":") >= 2 {
			token, platName, account, ok := parseLegacyTokenCredential(credential)
			if !ok {
				return proxyCredentialResult{Status: proxyCredentialRequired}
			}
			expectedToken := effectiveProxyToken(globalToken, lookup, platName)
			if expectedToken != "" && token != expectedToken {
				return proxyCredentialResult{
					PlatformName: platName,
					Account:      account,
					Status:       proxyCredentialFailed,
				}
			}
			return proxyCredentialResult{
				PlatformName: platName,
				Account:      account,
				Status:       proxyCredentialOK,
			}
		}

		platName, account := parseLegacyPlatformAccountIdentity(credential)
		if effectiveProxyToken(globalToken, lookup, platName) != "" {
			return proxyCredentialResult{
				PlatformName: platName,
				Account:      account,
				Status:       proxyCredentialFailed,
			}
		}
		return proxyCredentialResult{
			PlatformName: platName,
			Account:      account,
			Status:       proxyCredentialOK,
		}
	}

	token, platName, account, ok := parseLegacyTokenCredential(credential)
	if !ok {
		return proxyCredentialResult{Status: proxyCredentialRequired}
	}
	expectedToken := effectiveProxyToken(globalToken, lookup, platName)
	if expectedToken != "" && token != expectedToken {
		return proxyCredentialResult{
			PlatformName: platName,
			Account:      account,
			Status:       proxyCredentialFailed,
		}
	}
	return proxyCredentialResult{
		PlatformName: platName,
		Account:      account,
		Status:       proxyCredentialOK,
	}
}

func parseLegacyTokenCredential(credential string) (token string, platformName string, account string, ok bool) {
	colonIdx := strings.IndexByte(credential, ':')
	if colonIdx < 0 {
		return "", "", "", false
	}
	token = credential[:colonIdx]
	platformName, account = parseLegacyPlatformAccountIdentity(credential[colonIdx+1:])
	return token, platformName, account, true
}

func credentialProxyError(result proxyCredentialResult) *ProxyError {
	switch result.Status {
	case proxyCredentialOK:
		return nil
	case proxyCredentialRequired:
		return ErrAuthRequired
	default:
		return ErrAuthFailed
	}
}
